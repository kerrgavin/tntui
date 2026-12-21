# Third-party material

## System Reference Documents

The packs in `srd-packs/`, and entries in the test data, include material from the System Reference Documents 5.1 and 5.2 by
Wizards of the Coast LLC, under the Creative Commons Attribution 4.0 International License. The attribution is in
[srd-packs/LICENSE.md](srd-packs/LICENSE.md).

This is an unofficial project. It isn't affiliated with, endorsed or sponsored by Wizards of the Coast. Dungeons & Dragons
and D&D are trademarks of Wizards of the Coast LLC.

## 5etools

**Data:** the SRD packs were made from the structured copy of the SRD kept by the
[5etools](https://github.com/5etools-mirror-3/5etools-src) project, with thanks. The text itself is Wizards of the Coast's,
under the license above.

**Code:** parts of `internal/adapters`, `internal/render`, `internal/schema` and `internal/textutil` are ported from 5etools'
JavaScript. Comments in the code name the functions they port. That code is under the MIT License:

> Copyright (c) 2017 TheGiddyLimit and contributors
>
> Permission is hereby granted, free of charge, to any person obtaining a copy
> of this software and associated documentation files (the "Software"), to deal
> in the Software without restriction, including without limitation the rights
> to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
> copies of the Software, and to permit persons to whom the Software is
> furnished to do so, subject to the following conditions:
>
> The above copyright notice and this permission notice shall be included in all
> copies or substantial portions of the Software.
>
> THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
> IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
> FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
> AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
> LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
> OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
> SOFTWARE.

## Go modules

The libraries in [go.mod](go.mod), [Bubble Tea](https://github.com/charmbracelet/bubbletea) and Lip Gloss among them, are
downloaded when you build, each under its own license.
