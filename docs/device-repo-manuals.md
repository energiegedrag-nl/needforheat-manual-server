# Device repo manuals folder structure

When the source folder does not have a specific manual-type for a device, but there is a device folder with a `details.json` file, the repository_url will be used to find a 'manufacturer' version of that manual in the repository.

## Providing manuals in a device firmware repository

Anyone that makes firmware for a device, can supply manuals for that device firmware.

This can be done by using the following folder structure from the root of the repository.

### Folder structure

```text
.
└── docs/
    └── manuals/
        └── <manual_type>/
            ├── languages/
            │   ├── nl-NL.md
            │   └── en-US.md
            └── assets/
                └── ...
```

### `manual-type` directory

A folder for a manual type (e.g. `info`, or `installation`). 

It contains a `languages` folder and possibly an `assets` folder.

#### `languages/`

This folder contains markdown files for different languages. The names of the markdown files must be: `<language_code>.md` (e.g. `nl-NL.md` or `en-US.md`).

#### `assets/`

This folder contains assets that can be reffered to from manuals made in the `languages` folder. All assets should be placed here, to make sure they are handled correctly.

## Charts: `docs/manuals/charts.json`

Next to the manuals, a firmware repository can say which of its measurements a participant sees first in the app's charts, and how they are called. The app reads it from `/devices/<device type>/charts.json`; without it the app uses its own defaults.

```json
{
  "properties": [
    { "match": "co2__ppm", "level": "main", "names": { "nl-NL": "CO₂-concentratie", "en-US": "CO₂ concentration" } },
    { "match": "temp_in__degC", "level": "main", "names": { "nl-NL": "Temperatuur", "en-US": "Temperature" } },
    { "match": "e_use_(lo_|hi_)?cum__kWh", "level": "main", "chart": "electricity" },
    { "match": "e_ret_(lo_|hi_)?cum__kWh", "level": "main", "chart": "electricity", "below": true },
    { "match": "(battery|bbase)_.*", "level": "diagnostic" }
  ],
  "charts": {
    "electricity": { "nl-NL": "Elektriciteit", "en-US": "Electricity" }
  }
}
```

| Field | Meaning |
|---|---|
| `match` | Property name (physiquant__unit), or a regular expression that matches whole names |
| `level` | `main`: what the device is for, as the manual's *What does it measure?* lists; shown first, in this order. `diagnostic`: whether the device itself is well (battery, calibration); under a fold. Properties not listed are *more measurements*, also under a fold. |
| `chart` | Properties with the same `chart` share one chart; its title comes from `charts`. Lines of the same unit and level share a chart anyway. |
| `below` | A meter drawn below the zero line, such as electricity returned. |
| `names` | Name of the property per language (without the unit: the app adds it). A campaign can still override names on the server (`property_labels`). |

The manual source can override the whole file for a device type with `devices/<device type>/charts.json`. A file that is not valid JSON is skipped (see the server log).
