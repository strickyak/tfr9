# nekotos-16k.pak

NekotOS 16K Multiplayer Gaming Microkernel for **CoCo 2 (≥16 KB RAM)** and
**CoCo 3** using a **Copico-Centipede 32z** tethered to `tfr9/v5/build/tether`.

## Usage

```sh
# Auto-detects CoCo 2 or CoCo 3 and connects to default MCP (localhost:2321):
./tether.sh build/paks/nekotos-16k.pak

# Override player identity and MCP server via .pak arguments:
./tether.sh build/paks/nekotos-16k.pak \
    mcp=localhost:2321 handle=STR name="Strick" airport=ORD zone=America/Chicago

# Explicit host override (normally auto-detected):
./tether.sh build/paks/nekotos-16k.pak coco3 handle=YAK airport=SFO
```

## Command-Line Arguments

- `mcp=<host:port>` — NekotOS MCP / `lemma-waiter` TCP server (default: `localhost:2321`)
- `handle=<AAA>` — 3-letter player handle (default: `ZZZ`)
- `name=<string>` — Player display name / pseudonym (default: `No Name`)
- `airport=<AAA>` — 3-letter IANA airport code for timezone lookup (default: `ORD`)
- `zone=<IANA/Zone>` — Explicit timezone override (default: derived from `airport`)
- `coco2` / `coco3` — Override auto-detected host machine
- `mirror` / `trace=mirror` — Stream actual hardware video/VDG/PMODE writes from Centipede 32z to the browser console instead of the lightweight pieced-together VDG snoop (default: `nomirror` / `trace=none` for maximum performance)

## Live Console & Postmortem

- Browser console: `http://localhost:8080/` (auto-steps `:8080..:8099`; plain text at `/screen.txt`).
- On `gFatal` (or `/R CRASH`), 16 KB RAM is saved to `/tmp/postmortem-YYYYMMDD-HHMMSS-<hash>.pm`
  with MCP map paths embedded; decode with:
  ```sh
  ./build/tether -just-decode-pm=/tmp/postmortem-YYYYMMDD-HHMMSS-<hash>.pm
  ```
