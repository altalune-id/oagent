# Documentation

| Doc                                                   | What it covers                                                                          |
| ----------------------------------------------------- | --------------------------------------------------------------------------------------- |
| [architecture](architecture/README.md)                | the layers, surfaces, boot, kernel, domains and the embedded UI                         |
| [howto](howto/README.md)                              | "I want to add X": one recipe per kind of change, with Plan / Build / Review checklists |
| [deployment](deployment.md)                           | the Compose stack, its database roles, and how to verify a release                      |
| [install-with-ai](install-with-ai.md)                 | the Compose install steps a coding agent follows                                        |
| [data-plane](data-plane.md)                           | the `/api/v1/` integrator API: run an agent turn as an AG-UI stream, read and cancel it |
| [internal/boot/README.md](../internal/boot/README.md) | the current wiring: domains, surfaces, workers and boot order                           |
| [schema/README.md](../schema/README.md)               | the database schema and its constraints                                                 |
| [AGENTS.md](../AGENTS.md)                             | the rules every change follows, and the gates                                           |

When a recipe and the code disagree, the code shows the convention and the recipe is a bug: fix the recipe.
