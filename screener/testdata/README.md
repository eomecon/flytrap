# Golden files

These CSVs are the **reference implementation's own output** (`gobt -mode picks`,
spider's tool), produced over the sample snapshot at
`/data/home/kube/.orca/bots/wasp/bench/flytrap-oos/data` with default settings
and the frozen oracle set (`ORACLE.md` / `ORACLE.sha256` next to the tool).

| File | Command | Rows | sha256 |
| --- | --- | --- | --- |
| `gobt_full_20240311_20261127.csv` (== `picks_all_B.csv`) | `-from 2024-03-11 -to 2026-11-27` | 1,510 | `b233720de9c3c3b70d3d00d221444cea3bba34b3133ba6363747b92f82a79f4b` |
| `gobt_full_withA.csv` | same range, `-with-a` | 955 | `79e5d41201e3867df47dfb4e292db45a4f55f2aad09bcfd4b8edf90838c96c4a` |
| `gobt_day_20240930.csv` | `-date 2024-09-30` | 103 | `e0a249b00ecf6e5332335c736e7230f5e288304cd01f246a819b8736945722ff` |
| `gobt_day_20240930_withA.csv` | `-date 2024-09-30 -with-a` | 103 | `2acb1cff243f18466ed6515306b21e4737443b16a52e79afd93b3b0bcae27c54` |

Two combinations are too large to vendor (4.9 MB / 1.5 MB). Their tests assert the
row count and the sha256 of our own encoding, and additionally diff the whole file
byte-for-byte when the reference copy is reachable via `FLYTRAP_GOLDEN_DIR`
(default `/data/home/kube/.orca/bots/badger/bench/screener-golden`):

| File | Command | Rows | sha256 |
| --- | --- | --- | --- |
| `gobt_full_withC.csv` | full range, `-with-c` | 57,751 | `0362141728948ce650ce05b1fe2b67303778915e59a7faf222933ac61ed5d5eb` |
| `gobt_full_withAC.csv` | full range, `-with-a -with-c` | 14,721 | `8694bc97760c679026951c81455e35f8f12605a34b85b209a5d33c200cbc7217` |

`go test ./screener` needs the market data as well (see `oracle_test.go`); it
skips these tests when the snapshot is absent, so `go test ./...` stays green
anywhere.

Do not edit these files to make a test pass — a mismatch means the port drifted
from the reference.
