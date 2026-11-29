# Golden files

These CSVs are the **reference implementation's own output** (`gobt -mode picks`,
spider's tool), produced over the sample snapshot at
`/data/home/kube/.orca/bots/wasp/bench/flytrap-oos/data` with the frozen oracle
set (`ORACLE.md` / `ORACLE.sha256` next to the tool). One-word (一字) bars are
excluded on both branches, so `is_yiziban` is 0 in every row of every file.

| File | Command | Rows | sha256 |
| --- | --- | --- | --- |
| `gobt_full_v2_B.csv` (== `picks_all_B.csv`) | `-from 2024-03-11 -to 2026-11-27` | 1,510 | `b233720de9c3c3b70d3d00d221444cea3bba34b3133ba6363747b92f82a79f4b` |
| `gobt_full_v2_A.csv` | same range, `-with-a` | 955 | `79e5d41201e3867df47dfb4e292db45a4f55f2aad09bcfd4b8edf90838c96c4a` |
| `gobt_day_v2.csv` | `-date 2024-09-30` | 103 | `e0a249b00ecf6e5332335c736e7230f5e288304cd01f246a819b8736945722ff` |
| `gobt_dayA_v2.csv` | `-date 2024-09-30 -with-a` | 103 | `2acb1cff243f18466ed6515306b21e4737443b16a52e79afd93b3b0bcae27c54` |

Two combinations are too large to vendor (4.9 MB / 1.5 MB). Their tests assert the
row count and the sha256 of our own encoding, and additionally diff the whole file
byte-for-byte when the reference copy is present at
`/data/home/kube/.orca/bots/badger/bench/screener-golden` (a fixed path, not an
environment variable):

| File | Command | Rows | sha256 |
| --- | --- | --- | --- |
| `gobt_full_v2_C.csv` | full range, `-with-c` | 57,747 | `2a034fe1351592ae6d10bb5f5268f953811ebfc003d275bad48b93fdefd0afd8` |
| `gobt_full_v2_AC.csv` | full range, `-with-a -with-c` | 14,720 | `b5a1db3b086b56bc8a72268ec7107d9b948ac6e06727103255d91566b88022b8` |

`go test ./screener` needs the market data as well (see `oracle_test.go`); when the
snapshot is absent those tests skip and the reason starts with
`GOLDEN NOT VERIFIED: data dir missing`, so a green run without the data is never
mistaken for a verified one.

Do not edit these files to make a test pass — a mismatch means the port drifted
from the reference.
