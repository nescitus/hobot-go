# Hobot-Go

Hobot-Go is a classical Monte Carlo Tree Search Go engine *derived from Michi-c2* and *implemented in Go*. It extends the original engine with additional tactical knowledge, modified search heuristics, configurable spatial patterns and some diagnostic facilities.
In short, it is a Go engine built with late-2000s technology.

For the original engine, see https://github.com/db3108/michi-c2
(c) 2015 Petr Baudis <pasky@ucw.cz> Denis Blumstein <db3108@free.fr>

Hobot keeps MIT license after Michi-c2

## Ancestry and contributions

Hobot-Go is derived from Michi-c2, which provided:

- Board indexing and incremental block/liberty representation.
- Bit-encoded local patterns.
- Ladder reading and tactical move generation.
- MCTS with AMAF/RAVE.
- Playout policy.
- Spatial pattern representation.
- A database of over one million spatial patterns.
- Common fate graph distances.

Nakade central point detection has been intentionally modelled after Michi's big brother - Pachi. Detecting connections
between blocks of stones is similar to Pachi, but arrived at independently through basic Go knowledge.

Hobot's own contributions include:

- Reimplementation in Go, because writing a Go program in Go sounds fun.
- Numerous specialized tactical readers, giving the engine some of the board awareness of a 20 kyu player.
Surprisingly, teaching a Monte Carlo engine things that human beginners take for granted has proven one of the most productive directions of development.
- A more elaborate system of tactical and positional priors for the expansion phase of MCTS.
- Modified exploration formula, taking prior quality into account.
- Improved playout policy, including moves reducing enemy groups from three liberties to two and moves occupying nakade vital points.
- Ownership-based criticality used as a root prior multiplier, increasing weights of existing knowledge in areas where ownership is uncertain and correlated with the game outcome.
- Manual retuning of spatial pattern priors, mostly involving joseki and eliminating redundant patterns at the leaves.
- Small set of example patterns, sufficient for running Hobot on a 9x9 board but insufficient at larger boards.
- Support for negative pattern scores.
- Support for pattern annotations that modify the application of other heuristics.
- A symmetry-aware, human-editable 19x19 fuseki book (for now restricted to 3-5 initial moves).

Its estimated playing strength on the 19×19 board, while using a database of over a million patterns, created 
for Michi and then manually curated, is weak single-digit kyu.


## Build and run

Extract the archive into a fresh directory. It contains a complete Go module (standard library only), with the original optional pattern files kept external. Build and run:

```sh
go build -o hobot-go .
./hobot-go
```

On Windows: `go build -o hobot-go.exe .` then `hobot-go.exe` in Command Prompt (or `.\hobot-go.exe` in PowerShell). Run `go test -v ./...` for the regression tests.

The engine communicates using a subset of Go Text Protocol (GTP) version 2. Search progress goes to stderr; GTP responses go to stdout. It defaults to a 19×19 board, komi 7.5 and 4,500 simulations per move. The board supports sizes 7 through 19, including 9×9, 13×13 and 19×19.

## Known limitations

Hobot-Go is a single-threaded engine without a neural network. It implements simple ko, but not superko. Final area scoring does not automatically adjudicate dead groups.

Tactical readers are heuristic and do not constitute a complete life-and-death solver. Playing strength depends substantially on the quality of the supplied spatial pattern database.

Hobot badly needs some way to handle seki.

It is possible to artificially construct a 19x19 position that breaks Hobot by introducing too many stone strings.

## Developement plans

Hobot-Go will be developed very slowly (a busy year awaits me and Rodent chess engine will take precedence). Nevertheless
these are the areas that need some work

- Superko rule.
- Seki handling.
- Basic, uncommened sgf reading.
- Regression testing.
- Speed optimizations.
- More patterns cleanup.
- Reimplementing some diagnostics from Michi-c2.
