# Jordanfish

A Go chess engine with UCI support.

- Minimax with alpha-beta pruning, iterative deepening, and quiescence search
- Depth-preferred transposition table, killer moves, and history ordering
- Piece-square tables, endgame king evaluation, and pawn structure evaluation
- Rooks gain 20 centipawns on open files and 10 on files with only enemy pawns.
- Passed pawns on adjacent files earn a growing bonus when level or one rank apart. Only the front passer on each file counts.
- Mobility for knights, bishops, rooks, and queens, excluding friendly pieces and squares controlled by enemy pawns
- King safety based on pawn shelter, open files, and attacks near the king, with less weight as material comes off
- UCI reports for depth, score, nodes, time, NPS, and principal variation
- UCI time management, increments, and interruptible analysis

Build and test:

```sh
go build .
go test ./...
```

For terminal play, run `go run . -cli`. Enter moves like `e2e4` or `a7a8q`.
Use `engine` for a timed move (about one second) or `engine 8` for a fixed
depth of 8 plies. Use `draw` to offer or accept a draw,
`claim [move]` to claim a draw, and `resign` or `quit` to finish.

## UCI time controls

Run `go run .` for UCI mode. Set a position with `position startpos` or
`position fen ...`, then choose a search command. All times are in milliseconds.

| Command | Behavior |
| --- | --- |
| `go` | Use the one-second fallback when no clock or search limit is supplied. |
| `go depth 8` | Search up to 8 plies. |
| `go movetime 1000` | Spend up to about one second on this move. |
| `go wtime 60000 btime 45000 winc 1000 binc 1000` | Allocate time from the moving side's clock and increment. |
| `go wtime 60000 btime 45000 movestogo 12` | Budget for 12 moves until the next time control. |
| `go infinite` | Analyze until `stop`. |

Clock searches reserve up to 50 ms, divide the remaining time by `movestogo`
(default 30), and add 75% of the increment. An iteration can use up to twice
that target, capped at the available clock. Fixed `movetime` reserves up to
5 ms and takes priority over the normal allocation, still respecting the clock.
Add `depth N` to cap a timed search. A depth limit applies only to that command.

Use `isready` during search or `stop` to return the last completed iteration's
best move. If no iteration finished, the engine chooses a legal fallback.
Wait for `bestmove` before sending another position, `go`, or `quit` to avoid
interrupting the search. Piped input can end after a finite `go` command.

## Benchmarks

### Compare changes

From the project directory, run the PowerShell script with Git and Go installed.

```powershell
.\benchmark.ps1
```

With staged, unstaged, or new engine files, the script compares the working
tree against `HEAD`. With no engine edits, it compares the two most recent
commits that changed engine files. Edits to tests and documentation don't
affect baseline selection. Pass a revision to choose a different baseline.

```powershell
.\benchmark.ps1 HEAD~1
.\benchmark.ps1 -Bench . -Benchtime 500ms -Samples 7
```

The default runs the search benchmarks with five samples of three searches per
position. The second example runs all benchmarks. Both versions use the current
`benchmark_test.go` in temporary directories, so your checkout stays in place.
Older revisions must still support the functions used by the benchmarks.

To exercise transposition table replacement, compare the starting position
at depth 8. This longer benchmark is separate from the default search suite.

```powershell
.\benchmark.ps1 -Bench '^BenchmarkDeepSearch$' -Benchtime 1x -Samples 3
```

The table compares medians and shows percentage changes from the baseline.
Lower time per search is better. Check `nodes/op` to see if the engine searched
fewer nodes and `nodes/s` to see if it processed them faster. Small differences
can be timing noise.

If Windows blocks local scripts, run this command for a single session.

```powershell
powershell.exe -NoProfile -ExecutionPolicy RemoteSigned -File .\benchmark.ps1
```

### Run benchmarks directly

Run the full search three times per position for a quick comparison:

```sh
go test -run '^$' -bench '^BenchmarkSearch$' -benchtime=3x -benchmem
```

Each search starts with a fresh transposition table and uses iterative deepening.
The starting position and rook endgame use depth 6. Kiwipete uses depth 4
because its tactical exchanges extend the search. Compare `ns/op` (time per
search) alongside `nodes/op` (total work), `nodes/s` (throughput), `B/op`
and `allocs/op` (memory and allocation count per search).

Run all benchmarks, including move generation and perft, with
`go test -run '^$' -bench . -benchmem`. Add `-count=5` to see run-to-run variation.
