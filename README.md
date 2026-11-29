# bicep-docs

[![ci](https://github.com/christosgalano/bicep-docs/actions/workflows/ci.yaml/badge.svg?branch=main&event=push)](https://github.com/christosgalano/bicep-docs/actions/workflows/ci.yaml)
[![Go Report Card](https://goreportcard.com/badge/github.com/christosgalano/bicep-docs)](https://goreportcard.com/report/github.com/christosgalano/bicep-docs)
[![Go Reference](https://pkg.go.dev/badge/github.com/christosgalano/bicep-docs.svg)](https://pkg.go.dev/github.com/christosgalano/bicep-docs)
[![Github Downloads](https://img.shields.io/github/downloads/christosgalano/bicep-docs/total.svg?cacheSeconds=3600)](https://github.com/christosgalano/bicep-docs/releases)

![bicep-docs](assets/images/main-extra-small.png)

## Table of contents

- [Description](#description)
- [Installation](#installation)
- [Requirements](#requirements)
- [Usage](#usage)
  - [Arguments](#arguments)
  - [Output modes](#output-modes)
  - [Output formats](#output-formats)
  - [Writing to stdout](#writing-to-stdout)
  - [Custom templates](#custom-templates)
  - [Directory input and --pattern](#directory-input-and---pattern)
  - [Build engine](#build-engine)
  - [Checking documentation is up to date](#checking-documentation-is-up-to-date)
  - [Config file](#config-file)
  - [Example usage](#example-usage)
  - [Documentation format](#documentation-format)
- [CI integration](#ci-integration)
  - [GitHub Action](#github-action)
  - [pre-commit hook](#pre-commit-hook)
- [bicep-docs vs bicep docs generate](#bicep-docs-vs-bicep-docs-generate)
- [Upgrading to v1.10](#upgrading-to-v110)
- [Contributing](#contributing)
- [License](#license)

## Description

**bicep-docs** is a command-line tool that generates documentation for Bicep templates.

## Installation

### Homebrew

```bash
brew tap christosgalano/christosgalano
brew install bicep-docs
```

### Chocolatey

```bash
choco install bicep-docs
```

### Go

```bash
go install github.com/christosgalano/bicep-docs/cmd/bicep-docs@latest
```

### Binary

Download the latest binary from the [releases page](https://github.com/christosgalano/bicep-docs/releases/latest).

## Requirements

To run bicep-docs, either the Azure CLI or the Bicep CLI must be [installed](https://learn.microsoft.com/en-us/azure/azure-resource-manager/bicep/install).

| CLI   | Minimum Required Version |
| ----- | ------------------------ |
| Azure | 2.77.0                   |
| Bicep | 0.38.3                   |

## Usage

bicep-docs is a command-line tool that generates documentation for Bicep templates.

Given an input Bicep file or directory, it parses the file(s) and generates corresponding documentation in Markdown format.

This can be used to automatically create and update documentation for your Bicep templates.

If the input is a directory, then for each `main.bicep` it will generate a `README.md` in the same directory. This happens recursively for all subdirectories (use `--pattern` to document other files, see [below](#directory-input-and---pattern)).

If the input is a Bicep file, the output must be a file; otherwise, an error will be returned.

The default value for the output is `README.md`, relative to the directory where the command is executed (`<name>.docs.json` with `--format json`).

**CAUTION:** By default (`--mode auto`), if the Markdown file already exists and has no [markers](#output-modes), it will be **overwritten**. To keep the rest of the file untouched, use the [inject mode](#output-modes).

### Arguments

Regarding the arguments `--include-sections` and `--exclude-sections`, the available sections are: `description`, `usage`, `modules`, `resources`, `dependencies`, `extensions`, `parameters`, `parameter-files`, `uddts`, `udfs`, `variables`, `outputs`.

The default sections ordered are `description,usage,modules,resources,dependencies,extensions,parameters,parameter-files,uddts,udfs,variables,outputs`. The default input for `--exclude-sections` is `''`.  This ensures backward compatibility with the previous version.

The order of the sections is respected when including them.

When excluding sections, the result will be the default sections minus the excluded ones (e.g. `--exclude-sections description,usage` will include `modules,resources,dependencies,extensions,parameters,parameter-files,uddts,udfs,variables,outputs` in that order).

Both arguments cannot be provided at the same time, unless the `--include-sections` argument is the same as the default sections (e.g. `--include-sections description,usage,modules,resources,dependencies,extensions,parameters,parameter-files,uddts,udfs,variables,outputs`).

The `--show-all-decorators` flag can be used to include additional columns in the documentation tables showing constraint information from Bicep decorators (allowed values, min/max constraints, exportable status, etc.). By default, these details are hidden to keep the documentation concise.

The `--no-title` flag omits the top-level `# <name>` heading from the generated documentation. This is handy when the output is injected into a file that already has its own title.

The `--mode` flag controls how the output file is written (see [Output modes](#output-modes)).

The `--format` flag selects Markdown (default) or JSON output (see [Output formats](#output-formats)). The `--output -` value writes to stdout (see [Writing to stdout](#writing-to-stdout)). The `--template` flag renders the Markdown with your own template (see [Custom templates](#custom-templates)).

The `--pattern` flag selects which files are documented when the input is a directory (see [Directory input and --pattern](#directory-input-and---pattern)).

The `--engine` flag selects how templates are compiled (see [Build engine](#build-engine)).

The `--check` flag verifies the documentation without writing it (see [Checking documentation is up to date](#checking-documentation-is-up-to-date)).

The `--config`/`-c` flag loads settings from a YAML file (see [Config file](#config-file)).

### Output modes

The `--mode` flag accepts the following values:

| Mode      | Behavior                                                                                                                                  |
| --------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `auto`    | The default. Behaves as `inject` if the existing file contains the markers, otherwise as `replace`.                                       |
| `replace` | Overwrites the whole file with the generated documentation.                                                                               |
| `inject`  | Updates only the content between the markers and keeps everything else untouched. See below for what happens when there are no markers.   |

The markers are:

```markdown
<!-- BEGIN_BICEP_DOCS -->
<!-- END_BICEP_DOCS -->
```

Each marker must appear exactly once, alone on its own line, and `BEGIN` must come before `END`. Malformed markers (a missing, duplicated or misordered marker) are reported as an error and the file is left untouched.

If marker text appears but not alone on its own line (for example inside a sentence), `auto` and `inject` mode error instead of replacing the file.

The generated content follows the line endings of the existing file, so a file with CRLF line endings stays CRLF (and `--check` works on Windows checkouts).

In `inject` mode, if the file has no markers, a marked block containing the documentation is appended to the end of the file. If the file does not exist, it is created with the marked block.

For example, to keep a hand-written README and let bicep-docs maintain only a part of it:

```markdown
# My module

Hand-written introduction.

<!-- BEGIN_BICEP_DOCS -->
<!-- END_BICEP_DOCS -->

Hand-written notes.
```

```bash
bicep-docs --input main.bicep --no-title
```

### Output formats

The `--format` flag (or the `format` config key) selects the format of the documentation:

| Format     | Behavior                                                                                                      |
| ---------- | ------------------------------------------------------------------------------------------------------------- |
| `markdown` | The default. The built-in Markdown layout, or the layout of a [custom template](#custom-templates).           |
| `json`     | The documentation model as JSON, for tools that want to process the documentation (indented by two spaces).  |

JSON output has no markers: the file is written as is, so `--mode inject` is an error with `--format json` (`auto` and `replace` behave the same: the file is overwritten). `--check` compares the bytes, like for Markdown, and `--no-title`, `--include-sections`, `--exclude-sections` apply: sections that are not selected are left out, and so is the `title` with `--no-title`. `--template` cannot be combined with `--format json`.

Without `--output`, the file is named after the template, so a Markdown `README.md` is never overwritten:

- File input: `<name>.docs.json` in the current directory (`main.bicep` gives `main.docs.json`), or next to the input file if the input comes from the config file
- Directory input: `<name>.docs.json` next to every matched template (`main.bicep` gives `main.docs.json`, not `README`)

```bash
bicep-docs --input main.bicep --format json
bicep-docs --input ./bicep --format json --check
```

The document looks like this (a shortened example, in the order in which the keys appear):

```json
{
  "schemaVersion": 1,
  "title": "Storage account",
  "description": "Deploys a storage account.",
  "parameters": [
    {
      "name": "sku",
      "type": "string",
      "required": false,
      "description": "Replication of the storage account.",
      "defaultValue": "Standard_LRS",
      "defaultBicep": "'Standard_LRS'",
      "allowedValues": ["Standard_LRS", "Standard_GRS"]
    }
  ],
  "outputs": [{ "name": "id", "type": "string" }]
}
```

Every field except `schemaVersion`, `required` and the names and types is omitted when empty:

| Key                    | Content                                                                                                                                                                                   |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `schemaVersion`        | The version of the schema, currently `1`                                                                                                                                                  |
| `title`                | The `metadata name` of the template, or its file path (see [Config file](#config-file)); omitted with `--no-title`                                                                         |
| `description`          | The description of the template                                                                                                                                                           |
| `usage`                | `snippet` (Bicep code of a module that uses the template, without a code fence) and `notes`                                                                                               |
| `modules`              | `symbolicName`, `source`, `condition`, `batchSize`, `description`                                                                                                                         |
| `resources`            | `symbolicName`, `type`, `apiVersion`, `docsUrl`, `existing`, `nullIfNotFound`, `batchSize`, `condition`, `retryOn`, `onlyIfNotExists`, `description`                                      |
| `dependencies`         | `nodes` (`name`, `type`, `module`, `existing`, `source`; only the nodes that take part in an edge, sorted by name) and `edges` (`from`, `to`; in deployment order, sorted, without duplicates) |
| `extensions`           | `alias`, `provider`, `version`                                                                                                                                                            |
| `parameters`           | `name`, `type`, `required`, `nullable`, `secure`, `description`, `defaultValue`, `defaultBicep`, `allowedValues`, `minLength`, `maxLength`, `minValue`, `maxValue`                         |
| `parameterFiles`       | `files` (paths relative to the template, sorted) and `parameters`: per parameter its `name` and `values` (`file`, `value`, `secure`, `inheritedFrom`)                                       |
| `userDefinedTypes`     | `name`, `type`, `description`, `nullable`, `sealed`, `exportable`, `source`, `minLength`, `maxLength`, `minValue`, `maxValue` and `properties` (`name`, `type`, `description`, `nullable`, constraints) |
| `userDefinedFunctions` | `name`, `description`, `exportable`, `source`, `parameters` (`name`, `type`), `outputType`                                                                                                |
| `variables`            | `name`, `description`, `exportable`                                                                                                                                                       |
| `outputs`              | `name`, `type`, `nullable`, `secure`, `description`, `minLength`, `maxLength`, `minValue`, `maxValue`                                                                                     |

- A `type` is plain: a primitive type, the name of a user-defined type, or an array (`string[]`, `myType[]`). The security flag is the separate field `secure`, so `securestring` is `string` with `"secure": true`. A parameter whose type contains a secure value (a `@secure()` user-defined type, an object with a `@secure()` property, an array of such types) is `secure` too, and so is a parameter typed from a resource (`resourceInput<'...'>`, also nested), whose schema may contain secrets the compiled template does not mark
- Descriptions are raw text (line breaks are not replaced by `<br>` as in the Markdown tables)
- `defaultValue` is the default of a parameter as JSON and `defaultBicep` the same in Bicep syntax. Required parameters have neither. A nullable parameter without a default has no `defaultValue` and the `defaultBicep` `null`
- The values of secure parameters in `parameterFiles` are never included: `secure` is set instead of `value`. Likewise a secure parameter has neither `defaultValue`, `defaultBicep` nor `allowedValues`, and the usage snippet comments its line out (`// name: (secure default hidden)`)
- Sections that are not selected, or that are empty, are omitted. The order of the keys is fixed, and the items keep the order of the Markdown tables, so the output is deterministic

**Schema compatibility:** within a `schemaVersion`, changes are additive only: new keys may appear, but existing keys are neither renamed, removed nor changed in meaning. A change that is not additive increases `schemaVersion`. Consumers should ignore keys they do not know.

### Writing to stdout

`--output -` (or `output: "-"` in the config file) writes the documentation of a single Bicep file to stdout instead of a file. It works for Markdown, [JSON](#output-formats) and [custom templates](#custom-templates).

- The input must be a file: with a directory, an error is returned
- It cannot be combined with `--check`, as there is no file to compare
- The mode does not matter: there is no existing file to inject into, so `auto` and `inject` behave like `replace` (the output is exactly what would be written to a new file)
- Nothing but the documentation is written to stdout: verbose messages and warnings go to stderr

```bash
bicep-docs --input main.bicep --output -
bicep-docs --input main.bicep --output - --format json | jq '.parameters[].name'
```

### Custom templates

`--template <file>` (or the `template` config key) renders the Markdown with a Go [text/template](https://pkg.go.dev/text/template) instead of the built-in layout. A relative `template` path in the config file is resolved against the directory of the config file, like `input` and `output`.

The template is executed with the document of the [JSON output](#output-formats) as data, so the field names are the JSON keys with a capital first letter: `.Title`, `.Description`, `.Usage.Snippet`, `.Parameters`, `.Resources`, ... (`.SchemaVersion` too). Only the selected sections are filled in; the others are empty, so select the sections the template uses (`--include-sections`, `--exclude-sections`). `.Title` is empty with `--no-title`: bicep-docs prints no title itself with a template, so whether and how to print `.Title` is up to the template.

```gotmpl
# {{ .Title }}

{{ .Description | default "No description." }}

| Name | Type | Default |
| --- | --- | --- |
{{- range .Parameters }}
| {{ code .Name }} | {{ .Type }} | {{ .DefaultBicep | code | mdEscape }} |
{{- end }}
```

Functions, in addition to the ones of text/template:

| Function       | Description                                                                                                                       |
| -------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `join`         | `join ", " .List` joins the elements of a list (strings or any other values) with a separator                                    |
| `code`         | Inline code span that is safe for backticks; line breaks become spaces, empty text stays empty                                    |
| `mdEscape`     | Escapes pipes and turns line breaks into `<br>`, for table cells                                                                   |
| `default`      | `default "fallback" .Value` returns the fallback if the value is empty (`nil`, `""`, `0`, `false`, an empty list or map)          |
| `toJSON`       | Compact JSON of a value, e.g. `{{ toJSON .DefaultValue }}`                                                                        |
| `bicepLiteral` | A decoded JSON value (`.DefaultValue`, an element of `.AllowedValues`) in Bicep syntax                                            |
| `lower`, `upper`, `trim` | Lower case, upper case, and trimming of white space                                                                     |

Notes:

- The separator and the fallback come first, so that the functions work in a pipeline: `{{ .Description | default "-" }}`
- A reference to a key that does not exist is an error (`missingkey=error`), and so is a call that fails. The error names the template file and the line, e.g. `template: docs.tmpl:7:5: executing "docs.tmpl" at <.Nope>: can't evaluate field Nope in type *types.Document`. A template that cannot be parsed is reported the same way, before any file is documented
- The result is treated like generated Markdown: the [modes](#output-modes) (`auto`, `replace`, `inject` with markers) apply, `--check` compares the output, CRLF line endings of an existing file are kept, and trailing blank lines are normalized to a single line break
- `--template` cannot be combined with `--format json`. With a directory input the template is applied to every matched file
- To switch from a template in the config file to the built-in layout for one run, pass an empty template: `--template ''`

A complete example, with its config file, can be found in [examples/template](examples/template).

### Directory input and --pattern

When the input is a directory, `--pattern` selects the Bicep files to document. It is a basename glob (default `main.bicep`), e.g. `--pattern '*.bicep'` or `--pattern '*.module.bicep'`.

- Only files with the `.bicep` extension are matched, and hidden directories (starting with a `.`) are skipped
- Each match gets a Markdown file next to it: `README.md` only for `main.bicep`, and `<stem>.md` for every other match (e.g. `storage.module.bicep` produces `storage.module.md`)
- If two matches would write the same output file (compared case-insensitively), an error is returned. For example, a match named `readme.bicep` (in any case) is rejected because its output would collide with `README.md`
- If no file matches, a warning is printed; with `--check` this is an error (exit code `1`)
- Without a config file, the title of a template without a `metadata name` is relative to the input directory. Add a `metadata name` to your templates for stable titles that do not depend on where the command is run
- Providing `--pattern` together with a file input is an error

```bash
bicep-docs --input ./bicep --pattern '*.module.bicep'
```

### Build engine

bicep-docs compiles every template to ARM JSON with the Bicep CLI. The `--engine` flag (or the `engine` config key) selects how:

| Engine    | Behavior                                                                                                         |
| --------- | ---------------------------------------------------------------------------------------------------------------- |
| `auto`    | (default) One long-lived `bicep jsonrpc` process serves all files; falls back to `build` if it cannot be started |
| `jsonrpc` | Like `auto`, but fails instead of falling back                                                                   |
| `build`   | One `bicep build` (or `az bicep build`) process per file, as in previous versions                                |

The Bicep binary is, in order: the path in the `BICEP_DOCS_BICEP` environment variable (it must exist), `bicep` on the `PATH`, the binary managed by the Azure CLI (`~/.azure/bin/bicep`, or `$AZURE_CONFIG_DIR/bin`). Without any Bicep binary, only the `build` engine is available, through `az bicep build`. With `--verbose`, the version and engine in use are printed (`Using Bicep 0.49.2 (jsonrpc)`), as well as the reason for a fallback.

The `jsonrpc` engine avoids starting a Bicep process (about half a second each) per file, so large directories are documented several times faster (50 templates: about 0.6 s instead of 2.3 s in a local benchmark). The generated documentation is the same with every engine. Registry modules that are not restored yet are restored automatically.

```bash
bicep-docs --input ./bicep --engine build
BICEP_DOCS_BICEP=/opt/bicep/bicep bicep-docs --input ./bicep --verbose
```

### Checking documentation is up to date

The `--check` flag verifies that the documentation is up to date without writing anything. Every missing or out-of-date file is listed on stderr and the exit code is `1`; otherwise the exit code is `0`. This makes it suitable for detecting documentation drift in CI (see [CI integration](#ci-integration)).

```bash
bicep-docs --input ./bicep --check
```

`--check` is a command-line-only option and cannot be set in the config file.

### Config file

Settings can be provided in a YAML file. bicep-docs reads `.bicep-docs.yaml` (or `.bicep-docs.yml`) from the directory where it is run, if present; use `--config`/`-c` to load a different file.

```yaml
# .bicep-docs.yaml
input: ./bicep
output: docs/README.md        # ignored if input is a directory; "-" writes to stdout
mode: auto                    # auto | replace | inject
format: markdown              # markdown | json
template: docs.tmpl           # custom template (relative to this file); not with format: json
pattern: "*.bicep"            # directory input only
engine: auto                  # auto | jsonrpc | build
include-sections:             # or exclude-sections, not both
  - description
  - parameters
  - outputs
show-all-decorators: true
no-title: false
verbose: false
```

All keys are optional: `input`, `output`, `mode`, `format`, `template`, `pattern`, `engine`, `include-sections`, `exclude-sections`, `show-all-decorators`, `no-title` and `verbose`. Unknown keys and values of the wrong type are rejected. An annotated example can be found in [examples/config](examples/config/.bicep-docs.yaml).

- Precedence: flags on the command line > config file > defaults
- Setting `--include-sections` or `--exclude-sections` on the command line replaces **both** section keys of the config file
- Relative `input`, `output` and `template` paths are resolved against the directory of the config file, not the working directory
- `--input` may be omitted when the config file provides `input`
- When `input` comes from the config file and no output is set (flag or config), the default output is `README.md` (`<name>.docs.json` with `format: json`) next to the input file; without a config file, it is `README.md` relative to the directory where the command is executed
- When a config file is used, the title of a template without a `metadata name` is derived from a path relative to the config file's directory

### Example usage

Parse a Bicep file and generate a Markdown file:

```bash
bicep-docs --input main.bicep --output readme.md
```

Parse a Bicep file and generate a README.md file in the same directory:

```bash
bicep-docs -i main.bicep
```

Parse a directory and generate a README.md file for each main.bicep file with verbose output:

```bash
bicep-docs -i ./bicep -V
```

Parse a Bicep file and generate a README.md excluding the user-defined sections:

```bash
bicep-docs --input main.bicep --exclude-sections udfs,uddts
```

Parse a Bicep file and generate a README.md including only the resources and modules in that order:

```bash
bicep-docs --input main.bicep --include-sections resources,modules
```

Parse a Bicep file and generate comprehensive documentation with all decorator information:

```bash
bicep-docs --input main.bicep --show-all-decorators
```

Update only the marked region of an existing file, without a title:

```bash
bicep-docs --input main.bicep --output docs.md --mode inject --no-title
```

Document every `*.bicep` file in a directory:

```bash
bicep-docs --input ./bicep --pattern '*.bicep'
```

Write the documentation as JSON (to `main.docs.json`), or print it to stdout:

```bash
bicep-docs --input main.bicep --format json
bicep-docs --input main.bicep --output -
```

Render the documentation with a custom template:

```bash
bicep-docs --input main.bicep --template docs.tmpl
```

Fail if any documentation is out of date:

```bash
bicep-docs --input ./bicep --check
```

Use a config file:

```bash
bicep-docs --config ./.bicep-docs.yaml
```

More examples can be found in the [examples](examples) directory.

### Documentation format

The documentation has the following format:

```markdown
# module name | file name

## Description

...

## Usage

...

## Modules

table of modules

## Resources

table of resources

## Dependencies

Mermaid diagram of the dependencies between the resources and modules

## Extensions

table of extensions

## Parameters

table of parameters

## Parameter Files

table of the values the .bicepparam files assign to the parameters

## User Defined Data Types (UDDTs)

table of UDDTs

For every UDDT u with properties, a sub-section is created:

### u

table of properties

...

## User Defined Functions (UDFs)

table of UDFS

## Variables

table of variables

## Outputs

table of outputs

```

### Handling of Loops

The tool follows these conventions when documenting resources, modules, variables, and outputs that use copy/loop constructs:

**Resources and Modules:**
- For resource/module arrays (using copy loops), only the base resource/module is documented with its symbolic name
- The documentation shows the type and description once, rather than documenting each iteration
- Example:
  ```bicep
  resource storageAccount 'Microsoft.Storage/storageAccounts@2023-01-01' = [for i in range(0, 5): {...}]
  module appService 'br/modules:app:v1' = [for env in environments: {...}]
  ```
  Each is documented as a single entry in their respective tables

**Variables and Outputs:**
- For array comprehension variables/outputs (using copy), the item is documented once with its description
- Both the array item and its transformed version are included in the documentation
- Example:
  ```bicep
  var storageConfigs = [for i in range(0, length(locations)): {...}]
  var ipFormatWithDuplicates = [for this in storageConfigs: {...}]

  output resourceIds array = [for i in range(0, length(locations)): storageAccount[i].id]
  output names array = [for config in storageConfigs: config.name]
  ```
  Each appears as a single entry in their respective tables

This approach keeps the documentation clean and focused on the logical structure rather than implementation details.

### Conditional deployments and resource decorators

The tool documents deployment-behavior constructs on resources and modules:

**Conditions:**
- Resources and modules declared with `= if (condition)` are documented with their condition expression
- A "Condition" column is added to the resources/modules tables only when at least one entry is conditional
- Example:
  ```bicep
  resource storageAccount 'Microsoft.Storage/storageAccounts@2025-01-01' = if (deployStorage) {...}
  module network './network/main.bicep' = if (environment == 'prod') {...}
  ```

**Resource decorators:**
- `@retryOn(errorCodes, retryCount)` (Bicep >= 0.45.6): the decorator arguments are shown in a "Retry On" column
- `@onlyIfNotExists()` (Bicep >= 0.38.3): flagged in an "Only If Not Exists" column
- These columns are added to the resources table only when at least one resource uses the corresponding decorator

**Exported variables:**
- Variables annotated with `@export()` are marked in an "Exportable" column of the variables table when the `--show-all-decorators` flag is used
- Descriptions of exported variables are preserved even when the variable's description is only present in the compiled ARM template

### Resources, extensions, and imported items

- The resources table has an "API Version" column
- Existing resources are flagged in an "Existing" column, `nullIfNotFound` in a "Null If Not Found" column, and `@batchSize` in a "Batch Size" column. These columns are shown only when at least one resource uses them
- The modules table likewise gets a "Batch Size" column when a module uses `@batchSize`
- Types of Microsoft Graph resources (`Microsoft.Graph/...`) link to the Microsoft Graph Bicep reference
- The extensions section lists every extension declared in the template with its alias, provider and version
- Types and functions imported from other Bicep files are documented with a "Source" column showing the file they come from. The column is shown only when at least one item is imported
- The compiler-generated namespace prefix of imported names (e.g. `_1.`) is stripped only when the resulting name is unique (otherwise the compiler name, e.g. `_1.sizeT`, is kept)
- Resource-derived types are rendered in Bicep syntax, e.g. `resourceInput<'Microsoft.Storage/storageAccounts@2023-05-01'>.properties`
- The usage section renders default values in Bicep syntax where the ARM expression can be converted safely. Expressions that use ARM-only functions (such as `if`, `equals`, `not` or `and`) or that contain escaped string literals cannot be converted safely and are shown as `'[...]'` (adjust them manually if needed)
- If the Bicep build fails, every reported error diagnostic is shown, not only the first one

### Dependencies

The `dependencies` section draws the deployment graph of the template as a [Mermaid](https://mermaid.js.org/) flowchart, which GitHub, GitLab and many other Markdown renderers display as a diagram:

````markdown
## Dependencies

```mermaid
flowchart LR
  n_identity[["identity<br/>../../modules/identity/main.bicep"]]
  n_rg["rg<br/>Microsoft.Resources/resourceGroups"]
  n_rg --> n_identity
```
````

- An arrow points from a resource or module to the ones that depend on it, i.e. in deployment order
- Resources are rectangles labeled with the symbolic name and the resource type; modules have a double border and show the module source; existing resources have a dashed border
- Only the resources and modules that take part in a dependency are drawn; if there are none, the section is omitted
- Nodes and edges are sorted, so the output is stable
- The graph comes from the Bicep compiler, and only the `jsonrpc` [engine](#build-engine) can provide it. With the `build` engine (or an `auto` engine that fell back to it) the section is skipped and one warning is printed on stderr. With `--check` it is an error instead, because the documentation could not be compared without the section: use `--engine jsonrpc` or `--exclude-sections dependencies`

### Parameter files

The `parameter-files` section documents the values that `.bicepparam` files assign to the parameters of the template, one column per file:

```markdown
## Parameter Files

| Parameter | `env/dev.bicepparam` | `env/prod.bicepparam` |
| --- | --- | --- |
| appName | `'webapp-dev'` | `'webapp-prod'` |
| location | - | `'westeurope'`† |
| loggingKey | (secure) | (secure) |

† Inherited from `shared/base.bicepparam`
```

- A file belongs to a template if its `using` statement refers to it (files with `using none`, registry or template spec targets are ignored). Paths are compared case-insensitively on Windows only; elsewhere they must match exactly, so that two templates whose names differ only in case (possible on a case-sensitive file system) each get their own files
- The search root is the nearest directory above the template (the template's own directory included) that contains a `.git` entry (a directory, or the file that a worktree or submodule has), so parameter files that live next to the template, in a sibling folder or elsewhere in the repository are found. The root is the same for a directory input and a file input, which keeps `--check` consistent. If the template is not in a repository, only its own directory is searched. The whole tree below the root is searched (hidden directories are skipped) and read once per run, however many templates there are
- A parameter file that cannot be used (it cannot be read, the file it extends is missing or extends it back, or its structure is broken: a bracket that is never closed or has no opening one, an unterminated string, comment or interpolation) is skipped with one warning on stderr; the run does not fail. A file with a broken structure is never partly read, because the statements after the broken one would be folded into it and a value could end up in the row of another parameter
- If no file targets the template, the section is omitted
- Columns are the paths of the files relative to the template, with forward slashes, sorted
- The values are the **source text** of the assignments, not evaluated values: `readEnvironmentVariable('NAME', 'default')` is shown as written. Comments are dropped, line breaks become spaces and expressions longer than 60 characters are truncated with `…`
- `-` means that the file does not set the parameter
- A value that comes from a file extended with `extends` is followed by `†`, and the file is named below the table
- The value of a secure parameter is never shown, only `(secure)`. That includes parameters typed with a user-defined type (also an imported one) that is `@secure()` or has a `@secure()` property, and arrays and objects of such types. The same holds for parameters typed from a resource (`resourceInput<'...'>`, also as a property of an object or a user-defined type, or as the item of an array): the compiled template does not say which parts of the resource schema are secret (for example `osProfile.adminPassword` of a virtual machine), so their values are hidden because their schema may contain secrets the compiled template does not mark. The Parameters table still shows their type. The defaults and the allowed values of secure parameters are hidden as well, in the Parameters table (also with `--show-all-decorators`), the Usage example and the JSON output
- Line breaks inside multi-line strings are normalized, so the output does not depend on the line endings of the files

### Folder structure

This tool is extremely useful if you are following this structure for your Bicep projects:

```text
.
├── bicep
│   │
│   ├── modules
│   │   ├── compute
│   │   │   ├── main.bicep
│   │   │   └── README.md
│   │   └── ...
│   │
│   ├── environments
│   │   ├── development
│   │   │   ├── main.bicep
│   │   │   ├── main.bicepparam
│   │   │   └── README.md
│   │   └── ...
```

## CI integration

Documentation can drift from the templates over time. Use `--check` in CI to fail when it does. In both integrations below the Bicep CLI or the Azure CLI (`az`) must be available on `PATH`.

### GitHub Action

```yaml
- uses: actions/checkout@v4
- uses: christosgalano/bicep-docs@v1.9.0
  with:
    input: ./bicep
    check: true
```

| Input          | Description                                                                                                                                                                                  | Default        |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------- |
| `version`      | bicep-docs release tag to install (e.g. `v1.9.0`), or `latest`. When empty, the version matching the action ref is used if it is a release tag (e.g. `@v1.9.0`), otherwise `latest`        | `''`           |
| `input`        | Bicep file or directory to document. When empty, `--input` is omitted so a `.bicep-docs.yaml`/`.bicep-docs.yml` in the working directory is respected; without one, `.` is used             | `''`           |
| `pattern`      | Basename glob selecting the files to document for a directory input (passed as `--pattern`)                                                                                                  | `''`           |
| `args`         | Extra arguments passed to bicep-docs, split on whitespace. Quotes are not interpreted and globs are not expanded: write `--pattern *.module.bicep`, without quotes                          | `''`           |
| `check`        | When `true`, pass `--check` so the step fails if the documentation is out of date                                                                                                            | `false`        |
| `install`      | When `false`, skip the download and use the bicep-docs already available on `PATH`                                                                                                           | `true`         |
| `github-token` | Token used to download the release (avoids API rate limits)                                                                                                                                  | `github.token` |

The action installs bicep-docs from the GitHub releases (this requires the GitHub CLI, `gh`, which is available on GitHub-hosted runners) and verifies the downloaded archive against the release's `bicep-docs_checksums.txt`. If neither `bicep` nor `az` is on `PATH`, the action reports an error; if only `az` is found, it runs `az bicep install`.

To document several file kinds in a directory, use the `pattern` input:

```yaml
- uses: christosgalano/bicep-docs@v1.9.0
  with:
    input: ./bicep
    pattern: '*.module.bicep'
    check: true
```

### pre-commit hook

```yaml
repos:
  - repo: https://github.com/christosgalano/bicep-docs
    rev: v1.9.0
    hooks:
      - id: bicep-docs
```

The hook runs `bicep-docs --input .` whenever a `.bicep` file changes, so it updates the documentation (a commit that changes it is stopped so you can stage the result). pre-commit builds bicep-docs itself (the hook uses `language: golang`, for which pre-commit bootstraps Go), but the Bicep CLI or the Azure CLI must still be on `PATH`.

Add `args` to override the default arguments, for example `args: [--input, ./bicep, --check]`.

The default `--input .` takes precedence over the `input` of a config file. In a repository that uses a `.bicep-docs.yaml`, set `args: []` so the config file's settings are used:

```yaml
hooks:
  - id: bicep-docs
    args: []
```

## bicep-docs vs bicep docs generate

Bicep v0.47 and later ships an experimental `bicep docs generate` command. bicep-docs is a separate, standalone tool that focuses on:

- zero-config output with sensible defaults
- an inject mode that updates only a marked region of an existing file
- `--check` for drift detection in CI, together with a GitHub Action and a pre-commit hook
- documenting non-exported variables and functions as well
- a dependency diagram and a matrix of the `.bicepparam` files that use the template
- a Usage snippet in Bicep syntax that compiles as written
- JSON output and Go custom templates over a versioned documentation model

## Upgrading to v1.10

v1.10 adds two sections to the default output, so existing documentation changes once:

- **Dependencies** appears for every template with at least one dependency between its resources and modules.
- **Parameter Files** appears for every template targeted by a `.bicepparam` file in the repository of the template (see [Parameter files](#parameter-files)).

Regenerate the documentation after upgrading, or exclude the sections (`--exclude-sections dependencies,parameter-files`, or `exclude-sections` in the config file) to keep it as it was. If you use the GitHub Action, pin its `version` input so a new release never changes your `--check` result unexpectedly.

The dependencies section needs the `jsonrpc` engine (Bicep CLI 0.29.45 or later, the default when available). With the `build` engine, a normal run skips the section with a warning, and `--check` fails instead of comparing against a different document.

## Contributing

Information about contributing to this project can be found in [CONTRIBUTING.md](CONTRIBUTING.md).

## License

This project is licensed under the [MIT License](LICENSE).
