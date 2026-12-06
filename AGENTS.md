# laravel-go-rijksregisternummer

Go port of setbased/rijksregisternummer: validate, format, parse and create Belgian national register numbers (rijksregisternummer, bis numbers) for Go and Laravel for Go. Community package, not affiliated with Laravel.

This package follows the bowerbird-si [package standards](https://github.com/bowerbird-si/package-kit/blob/1f7f588764c914e6abf4422ffcd0aca848cf0b9d/STANDARDS.md)
at the kit commit pinned in `kit.toml`. The skills in `.agents/skills/` teach the workflows; read the
matching one before you start:

| Task | Skill |
| --- | --- |
| Port an ability, build order, tandem ports | `port-package` |
| Conformance cases, fixtures, `parity.toml` | `php-parity` |
| A new release of setbased/rijksregisternummer | `track-upstream` |
| `docs/` | `package-docs` |
| The README, badges, claims | `readme` |
| Version bumps, changelog, deprecations | `versioning` |
| Releases | `release-package` |
| Review before a release | `review-port` |
| Kit upgrades | `adopt-kit` |
| Outside issues and pull requests | `triage-contributions` |
| Framework gaps | `upstream-contribution` |

## Rules

- `scripts/kit ci` passes before every pull request.
- Every public item has a doc comment naming the PHP equivalent, with an example.
- PHP is the oracle: the fixtures come from `laravel-rust-rijksregisternummer` with `scripts/kit parity
  sync`, never edited here.
- Implement from behaviour. setbased/rijksregisternummer is MIT-licensed and may be translated, keeping
  its licence text in `NOTICE`; never port from php-src.
- Vendored skills in `.agents/skills/` are never edited here; `kit upgrade` replaces them.
- No telemetry, no network calls the package's purpose doesn't need.
- Maintainers' commits and pull requests carry no AI attribution: no `Co-Authored-By:` trailer naming an AI
  tool and no "Generated with …" line. `.claude/settings.json` turns Claude Code's off, and `oss-check` fails
  such a commit when its Git author name is `Bowerbird SI`. Outside contributions are welcome however they
  were written. When merging one, a maintainer may remove AI attribution from a message, keeping the original
  author and every human co-author trailer.

## Layout

| Path | What |
| --- | --- |
| `*.go` | The `rrn` package, the module root |
| `docs/` | User documentation, published on oss.bowerbird.si |
| `design/` | Specs, decisions, threat model |
| `rrnrule/` | Validation rules for Laravel for Go |
| `testdata/conformance/` | The PHP fixtures, owned by `laravel-rust-rijksregisternummer` and copied with `scripts/kit parity sync`; `synthetic.json` there lists every made-up number |
| `parity.toml` | The coverage matrix |
| `kit.toml` | The kit pin and settings |
