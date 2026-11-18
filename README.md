IMC: Intermodule Communication API
==================================

`IMC.xml` defines the messages of the protocol; `IMC.xsd` is its schema.

    make validate        # check IMC.xml against IMC.xsd (needs xmllint)
    make check           # check what the schema cannot: duplicated IDs, unknown types,
                         # enumerations, units and message types (needs Go)

Documentation
-------------

The reference documentation is generated from `IMC.xml` by a Go program in
`doc/` that has no dependencies besides Go 1.22 or newer.

    make doc             # the working tree's IMC.xml, in doc/reference/current
    make doc-versions    # the same, plus every git tag in doc/reference/<tag>
    make doc-test        # the generator's tests
    make clean           # remove doc/reference

Open `doc/reference/index.html` in a browser; the site works from the file
system or any static web server. Every version has a page per message (fields,
byte offsets, payload size, units, ranges, enumerations, and the messages that
carry it), a page per category, the message format, the shared enumerations and
bitfields, the message groups, a search (`/` or `Ctrl+K`), and the changes since
the previous version: by default the nearest tag the current commit descends
from (`go run . -compare <tag>` in `doc/` picks another one).

Descriptions in `IMC.xml` may use paragraphs, `-` and `1.` lists, `# headings`,
`*emphasis*`, `**strong**`, ``` ``literals`` ```, `` :ref:`Message` ``, grid
tables and the `.. figure::` and `.. code-block::` directives; images are taken
from `doc/images`. CamelCase names of messages become links.

Continuous integration
----------------------

`.github/workflows/imc.yml` runs `make validate`, `make check` and the
generator's tests on every push and pull request. When a release tag
`imc-X.Y.Z` is pushed, it also checks that `IMC.xml` says version `X.Y.Z`, and
publishes the documentation of every release to https://imc.omst.pt, with the
newest release as "Current". To republish by hand, run the workflow from the
Actions tab with a release tag selected.

Publishing uses the `imc-docs` environment of the GitHub repository, which only
`imc-*` tags may use. Its SSH key can only write into the site folder on the
server. `.github/setup-docs-deploy.sh` creates it, and rotates it when run again.
