# Template Example

This example demonstrates custom templates (`--template`): the Markdown is rendered by your own Go
[text/template](https://pkg.go.dev/text/template) instead of the built-in layout.

The directory structure is as follows:

```text
template
├── .bicep-docs.yaml     # Config: input, template and the sections the template needs
├── docs.tmpl            # The custom template
└── bicep
    ├── main.bicep       # The documented Bicep file
    └── README.md        # Generated documentation
```

The template is executed with the documentation model, the same one that `--format json` prints, so the
field names are the keys of the JSON output (`.Title`, `.Description`, `.Parameters`, `.Resources`, `.Outputs`, ...).
Only the sections that are selected are filled in, which is why the config file lists the ones that `docs.tmpl` uses.
Besides the standard template functions, `join`, `code`, `mdEscape`, `default`, `toJSON`, `bicepLiteral`,
`lower`, `upper` and `trim` are available.

## Running the Example

1. Navigate to the `examples/template` directory.
2. Run the following command:

```bash
bicep-docs --verbose
```

The config file is picked up automatically. Because the input comes from the config file and no output is set,
the documentation is written to `bicep/README.md`, next to the input.

To verify that the documentation is up to date:

```bash
bicep-docs --check
```

To print the documentation instead of writing a file, or to get the model as JSON:

```bash
bicep-docs --output -
bicep-docs --output - --format json --template ''
```
