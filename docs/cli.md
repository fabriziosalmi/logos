# CLI

Without arguments the binary starts the server. `logos render` writes an SVG to stdout, `logos help` lists the commands.

## Render from flags

```bash
./logos render --format=favicon --scene=pure --color=neon --animation=vortex > logo.svg
```

Common flags:

- `--format`, `--scene`
- `--color`, `--color2`
- `--animation`, `--theme`
- `--shape`, `--texture`
- `--title`, `--subtitle`
- `--stroke`, `--badge`

The shape can also be an icon of an embedded pack, such as `lucide:rocket` or `hero:bolt`. Colors are names or hex values without `#`.

An unknown format, color, animation or shape is an error. `logos render -h` lists every flag.

## Render a configured app

```bash
./logos render example-app > favicon.svg
./logos render --format=og-card example-app > card.svg
```

The app is looked up in the file given with `--config`, otherwise in the file the server would load (see [Configuration](/configuration)).

Flags go before the app name. Only `--format` and `--config` apply to a configured app: its look comes from the configuration file, and any other flag is an error.
