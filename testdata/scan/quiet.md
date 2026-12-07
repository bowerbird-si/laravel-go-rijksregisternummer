| `rrn.BornUnknown(dayDigits)` | An unknown year and month | `'0000-00-DD'` |
It gives the same number as `rrn.BornInYear(1900, dayDigits)`.
rrn.Create(rrn.BornOn(2093, time.September, 17), 3, rrn.KindRijksregisternummer)
create('2093-02-30', 1)
create('2093-09-17', 0) or create('2093-09-17', 999)
create('1899-02-30', 998)
create('2199-10-19', 2)
create('2093-09-17', -3)
