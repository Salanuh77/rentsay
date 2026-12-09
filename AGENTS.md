# Landlord Atlas agent directory

Start with the [delivery workflow](CONTEXT.md). Use the [interface contract](work/01_contract/output/http.md) for parallel implementation. Open the lane matching your change.

- [API](work/02_build/api/CONTEXT.md)
- [Web](work/02_build/web/CONTEXT.md)
- [Acceptance](work/02_build/acceptance/CONTEXT.md)
- [Data](work/02_build/data/CONTEXT.md)
- [Market expansion and competitive source research](.agents/skills/rentsay-market-expansion/SKILL.md)
- [Manager listing verification](.agents/skills/rentsay-listing-evidence/SKILL.md)
- [Release](work/03_release/CONTEXT.md)

Use the [RentSay interface guide](DESIGN.md) for renter-facing changes.

For work started from Codex Cloud or a phone, the same lane contracts apply. GitHub verifies proposed changes and the [overnight GCP workflow](docs/gcp-qa.md) runs the browser and database suites independently. Operators working directly on a VM have [separate tmux sessions and private QA desktops](docs/agent-sessions.md).
