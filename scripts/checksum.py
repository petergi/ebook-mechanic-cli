"""Write a digest adjacent to a release artifact without replacing a prior file."""
from hashlib import sha256
from pathlib import Path
import sys

binary = Path(sys.argv[1])
with Path(str(binary) + ".sha256").open("x", encoding="ascii", newline="\n") as output:
    output.write(f"{sha256(binary.read_bytes()).hexdigest()}  {binary.name}\n")
