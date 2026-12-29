package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

// OperationType represents the type of batch operation
type OperationType string

const (
	// OperationValidate for batch validation
	OperationValidate OperationType = "validate"
	// OperationRepair for batch repair
	OperationRepair OperationType = "repair"
)

// BatchConfig configures batch processing behavior
type BatchConfig struct {
	// StoreDetail receives completed results serially before discarding bulky details.
	// A failure stops new work. Check ReportError after Execute returns.
	StoreDetail func(Result) error
	StopOnError bool
	SummaryOnly bool
	NumWorkers  int           // Number of concurrent workers
	Timeout     time.Duration // Per-file operation timeout
	RepairMode  RepairSaveMode
	BackupDir   string
	Aggressive  bool
}

// DefaultBatchConfig returns sensible defaults for batch processing
func DefaultBatchConfig() BatchConfig {
	return BatchConfig{
		NumWorkers: min(64, runtime.GOMAXPROCS(0)),
		Timeout:    30 * time.Second,
	}
}

// Task represents a single file to process
type Task struct {
	index     int
	cost      int64
	expected  os.FileInfo
	FilePath  string
	Operation OperationType
}

// Result contains the result of processing a single file
type Result struct {
	applied  bool
	Status   string
	FilePath string
	Report   *ebmlib.ValidationReport
	Repair   *ebmlib.RepairResult
	Error    error
}

// ProgressUpdate contains progress information
type ProgressUpdate struct {
	Completed int
	Total     int
	Current   string
}

var (
	ErrManual   = errors.New("invalid book needs manual repair")
	ErrInvalid  = errors.New("candidate failed validation, original retained")
	ErrRecovery = errors.New("exchange occurred, inspect recovery record before retrying")
	errSkipped  = errors.New("skipped after previous failure")
)

func (r Result) outcome() string {
	switch {
	case errors.Is(r.Error, ErrRecovery):
		return "recovery_required"
	case errors.Is(r.Error, ErrManual):
		return "manual_required"
	case errors.Is(r.Error, ErrInvalid):
		return "invalid"
	case errors.Is(r.Error, errSkipped):
		return "skipped"
	case errors.Is(r.Error, context.Canceled), errors.Is(r.Error, context.DeadlineExceeded):
		return "cancelled"
	case r.Error != nil:
		return "failed"
	case r.Repair != nil:
		if !r.Repair.Success || r.Repair.Error != nil {
			return "invalid"
		}
		if len(r.Repair.ActionsApplied) == 0 && !r.applied {
			return "unchanged"
		}
		return "repaired"
	case r.Report != nil:
		if r.Report.IsValid {
			return "valid"
		}
		return "invalid"
	default:
		return "failed"
	}
}

// MarshalJSON preserves legacy field names and makes Go errors readable.
func (r Result) MarshalJSON() ([]byte, error) {
	type wire Result
	var message *string
	if r.Error != nil {
		v := r.Error.Error()
		message = &v
	}
	return json.Marshal(struct {
		wire
		Error *string
	}{wire(r), message})
}

type BatchProcessor struct {
	reportErr  error
	config     BatchConfig
	ctx        context.Context
	cancel     context.CancelFunc
	progressCh chan ProgressUpdate
}

func NewBatchProcessor(ctx context.Context, c BatchConfig) *BatchProcessor {
	ctx, cancel := context.WithCancel(ctx)
	return &BatchProcessor{config: c, ctx: ctx, cancel: cancel, progressCh: make(chan ProgressUpdate, 1)}
}

func (bp *BatchProcessor) progress(p ProgressUpdate) {
	select {
	case <-bp.progressCh:
	default:
	}
	bp.progressCh <- p
}

// Execute owns both dispatch and progress. It always drains started jobs.
func (bp *BatchProcessor) Execute(files []string, op OperationType) []Result {
	defer bp.Cancel()
	defer close(bp.progressCh)
	paths := append([]string(nil), files...)
	sort.Strings(paths)
	n := len(paths)
	results := make([]Result, n)
	if n == 0 {
		return results
	}
	var planErr error
	seen := map[[2]uint64]bool{}
	tasks := make([]Task, n)
	for i, name := range paths {
		results[i].FilePath = name
		tasks[i] = Task{index: i, FilePath: name, Operation: op}
		if bp.ctx.Err() != nil || planErr != nil {
			continue
		}
		tasks[i].cost = estimateMemory(name)
		if op == OperationRepair {
			info, err := planSource(name)
			if err != nil {
				planErr = err
				continue
			}
			if seen[identity(info)] {
				planErr = fmt.Errorf("duplicate repair file %q", name)
			}
			seen[identity(info)] = true
			tasks[i].expected = info
		}
	}
	if bp.config.NumWorkers < 1 || bp.config.NumWorkers > 64 || bp.config.Timeout <= 0 {
		planErr = errors.New("jobs must be 1-64 and timeout must be positive")
	}
	if planErr != nil || bp.ctx.Err() != nil {
		for i := range results {
			results[i].Error = errors.Join(planErr, bp.ctx.Err())
			results[i].Status = results[i].outcome()
		}
		return results
	}
	jobs := make(chan Task)
	type finished struct {
		index  int
		result Result
	}
	completed := make(chan finished)
	var workers sync.WaitGroup
	for range min(n, bp.config.NumWorkers) {
		workers.Go(func() {
			for t := range jobs {
				result := bp.processTask(t)
				completed <- finished{t.index, result}
			}
		})
	}
	next, done, used := 0, 0, int64(0)
	var stop error
	for done < next || next < n && stop == nil {
		if bp.ctx.Err() != nil {
			stop = bp.ctx.Err()
		}
		var send chan Task
		var task Task
		var cancel <-chan struct{}
		if stop == nil {
			cancel = bp.ctx.Done()
			if next < n && used+tasks[next].cost <= batchBudget {
				send = jobs
				task = tasks[next]
			}
		} else if done == next {
			break
		}
		select {
		case <-cancel:
			stop = bp.ctx.Err()
		case send <- task:
			next++
			used += task.cost
		case f := <-completed:
			done++
			used -= tasks[f.index].cost
			r := f.result
			if r.Error == nil && r.Report == nil && r.Repair == nil {
				r.Error = errors.New("missing operation result")
			}
			r.Status = r.outcome()
			if bp.config.StopOnError && r.Status != "valid" && r.Status != "unchanged" && r.Status != "repaired" && stop == nil {
				stop = errSkipped
			}
			if store := bp.config.StoreDetail; store != nil && bp.reportErr == nil {
				if err := store(r); err != nil {
					bp.reportErr = err
					stop = errSkipped
				}
			}
			if bp.config.SummaryOnly || bp.config.StoreDetail != nil {
				r.discardDetails()
			}
			results[f.index] = r
			bp.progress(ProgressUpdate{Completed: done, Total: n, Current: r.FilePath})
		}
	}
	close(jobs)
	workers.Wait()
	for i := next; i < n; i++ {
		results[i].Error = stop
		results[i].Status = results[i].outcome()
	}
	return results
}

// ReportError is the first failure delivering detailed rows during Execute.
func (bp *BatchProcessor) ReportError() error { return bp.reportErr }

// processTask processes a single task
func (bp *BatchProcessor) processTask(task Task) Result {
	// Create timeout context for this operation
	ctx, cancel := context.WithTimeout(bp.ctx, bp.config.Timeout)
	defer cancel()

	result := Result{
		FilePath: task.FilePath,
	}

	if ctx.Err() != nil {
		result.Error = ctx.Err()
		return result
	}
	switch task.Operation {
	case OperationValidate:
		validator := NewValidateOperation(ctx)
		report, err := validator.Execute(task.FilePath)
		result.Report = report
		result.Error = err

	case OperationRepair:
		repairer := NewRepairOperation(ctx).WithAggressive(bp.config.Aggressive)
		repairer.expected = task.expected
		mode := bp.config.RepairMode
		if mode == "" {
			mode = RepairSaveModeBackupOriginal
		}
		repairResult, _, err := repairer.ExecuteWithSaveMode(task.FilePath, mode, bp.config.BackupDir)
		result.Repair = repairResult
		result.Error = err

	default:
		result.Error = fmt.Errorf("unknown operation %q", task.Operation)
	}

	return result
}

// ProgressChannel returns the channel for receiving progress updates
func (bp *BatchProcessor) ProgressChannel() <-chan ProgressUpdate {
	return bp.progressCh
}

// Cancel cancels the batch processing
func (bp *BatchProcessor) Cancel() {
	bp.cancel()
}

// BatchResult contains aggregated results of a batch operation
type BatchResult struct {
	Counts         map[string]int
	SkippedBackups []string `json:",omitempty"`
	Valid          []Result // Processed successfully and found valid
	Invalid        []Result // Processed successfully but found invalid
	Errored        []Result // Failed to process due to system/IO error
	Successful     []Result // Deprecated: use Valid
	Failed         []Result // Deprecated: use Invalid or Errored
	Duration       time.Duration
	Total          int

	// Repair-specific metrics
	Operation        OperationType // The operation that was performed
	RepairsAttempted int           // Number of repair attempts (for repair operations)
	RepairsSucceeded int           // Number of successful repairs (for repair operations)
	RepairsNoOp      int           // Number of successful no-op repairs (no actions applied)

	// Post-processing cleanup tracking
	RemovedFiles []string // Files removed during cleanup (system errors)
	MovedFiles   []string // Files moved to INVALID during cleanup (failed repairs)

	// Operation configuration
	Options BatchOptions // Settings used for this batch operation
}

// BatchOptions captures the operation settings for reporting
type BatchOptions struct {
	NumWorkers         int
	SkipValidation     bool
	NoBackup           bool
	Aggressive         bool
	RemoveSystemErrors bool
	MoveFailedRepairs  bool
	CleanupEmptyDirs   bool
}

// AggregateResults aggregates a list of results into a BatchResult
func AggregateResults(results []Result, duration time.Duration, operation OperationType) BatchResult {
	br := BatchResult{
		Counts:     map[string]int{},
		Valid:      make([]Result, 0),
		Invalid:    make([]Result, 0),
		Errored:    make([]Result, 0),
		Successful: make([]Result, 0), // Keeping for backward compatibility for now
		Failed:     make([]Result, 0), // Keeping for backward compatibility for now
		Duration:   duration,
		Total:      len(results),
		Operation:  operation,
	}

	for _, r := range results {
		if r.Error == nil && r.Repair == nil && r.Report == nil {
			r.Error = errors.New("missing operation result")
		}
		r.Status = r.outcome()
		br.Counts[r.Status]++
		if r.Status == "invalid" || r.Status == "manual_required" {
			br.Invalid = append(br.Invalid, r)
			br.Failed = append(br.Failed, r)
			if r.Repair != nil {
				br.RepairsAttempted++
			}
		} else if r.Error != nil {
			br.Errored = append(br.Errored, r)
			br.Failed = append(br.Failed, r)
			// Count as attempted repair if operation was repair
			if operation == OperationRepair && r.Status != "skipped" && r.Status != "cancelled" {
				br.RepairsAttempted++
			}
		} else {
			br.Valid = append(br.Valid, r)
			br.Successful = append(br.Successful, r)
			if r.Status == "repaired" {
				br.RepairsAttempted++
				br.RepairsSucceeded++
			}
			if r.Status == "unchanged" {
				br.RepairsNoOp++
			}
		}
	}

	return br
}

func (b *BatchResult) Unfinished() int { return b.Counts["cancelled"] + b.Counts["skipped"] }

func (r *Result) discardDetails() {
	if r.Report != nil {
		r.Report = &ebmlib.ValidationReport{IsValid: r.Report.IsValid, FilePath: r.FilePath}
	}
	if r.Repair != nil {
		r.Repair.Report = nil
		if len(r.Repair.ActionsApplied) > 0 {
			r.applied = true
			r.Repair.ActionsApplied = nil
		}
	}
}
