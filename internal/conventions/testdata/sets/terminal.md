# A spec with the tables of badges and of states

### Blocks

| Badge | In Spanish | Says | Color (SGR) |
|---|---|---|---|
| The topic: `SYNC`, `PHP`, `EXTENSIONS`, `SETTINGS`, `DOCTOR`, `PHPV` | `SYNC`, `PHP`, `EXTENSIONES`, `AJUSTES`, `DOCTOR`, `PHPV` | What the command is about | Black on cyan, `30;46` |
| `INFO` | `INFO` | What phpv is doing now | White on blue, `97;44` |
| `DONE` | `LISTO` | It ended well | Black on green, `30;42` |
| `WARNING` | `AVISO` | It ended, and something needs a look | Black on yellow, `30;43` |
| `ERROR` | `ERROR` | It could not be done | White on red, `97;41` |

### States

| State | In Spanish | Tone | Says |
|---|---|---|---|
| `ACTIVE` | `ACTIVA` | Good | The PHP that a terminal runs |
| `DONE` | `LISTO` | Good | A step ended |
| `UP TO DATE` | `AL DÍA` | Good | There is nothing newer |
| `INSTALLED` | `INSTALADA` | Accent, or Warning with a newer patch | It is on this machine |
| `DOES NOT LOAD` | `NO CARGA` | Bad | PHP starts without the extension |
| `ALREADY SO` | `YA ESTABA` | Faint | It was as the command leaves it |
