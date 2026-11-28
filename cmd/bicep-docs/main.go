/*
MIT License

Copyright (c) 2024 Christos Galanopoulos

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
*/

/*
bicep-docs is a command-line tool that generates documentation for Bicep templates.

Given an input Bicep file or directory, it parses the file(s) and generates corresponding documentation in Markdown format.
This can be used to automatically create and update documentation for your Bicep templates.

If the input is a directory, it will recursively parse all main.bicep files inside it.
The output will be a corresponding README.md file in the same directory as the main.bicep file.

If the input is a Bicep file, the output must be a file; otherwise an error will be returned.
The default value for the output is `README.md`, relative to he directory where the command is executed.

If the Markdown file already exists, it is overwritten by default (--mode replace). With --mode inject
(or --mode auto when the file contains them) only the content between the <!-- BEGIN_BICEP_DOCS -->
and <!-- END_BICEP_DOCS --> markers is updated and everything else in the file is preserved.
Use --no-title to omit the top-level title from the generated Markdown.

Azure CLI or the Bicep CLI must be [installed](https://learn.microsoft.com/en-us/azure/azure-resource-manager/bicep/install) for this tool to work.

Example usage:

Parse a Bicep file and generate a Markdown file:

	bicep-docs --input main.bicep --output readme.md

Parse a Bicep file and generate a README.md file in the same directory:

	bicep-docs -i main.bicep

Parse a directory and generate a README.md file for each main.bicep file with verbose output:

	bicep-docs -i ./bicep -V

Parse a Bicep file and generate a README.md excluding the user-defined sections:

	bicep-docs --input main.bicep --exclude-sections udfs,uddts

Parse a Bicep file and generate a README.md including only the resources and modules in that order:

	bicep-docs ---input main.bicep --include-sections resources,modules

Parse a directory and document every Bicep module file, e.g. storage.module.bicep -> storage.module.md:

	bicep-docs -i ./bicep --pattern '*.module.bicep'

Keep the settings in a config file (.bicep-docs.yaml in the working directory is picked up automatically);
flags given on the command line take precedence over it:

	bicep-docs --config .bicep-docs.yaml --mode replace

Check that the documentation is up to date without writing anything (exits with code 1 otherwise):

	bicep-docs -i ./bicep --check

For full usage details, run `bicep-docs --help`.
*/
package main

import (
	"os"

	"github.com/christosgalano/bicep-docs/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
