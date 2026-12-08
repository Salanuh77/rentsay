# Delivery workflow

A product increment passes through [contract](work/01_contract/CONTEXT.md), independent implementation lanes, and [release verification](work/03_release/CONTEXT.md). Each lane writes its own handoff and check verdict. Release reads those outputs and exercises the combined product. Application code lives in its native build directories. This workflow uses [ICM Architect](https://github.com/RinDig/icm-architect/tree/8bc2f5610d3843b3ffa31a142effe6b6337fef3c).
