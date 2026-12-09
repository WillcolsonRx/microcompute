# Third-Party Notices and Upstream Attribution

MicroCompute reuses and adapts proven open-source software. We gratefully acknowledge the following upstream projects and preserve their full copyright notices and permission notices below:

## 1. Road Runner (`github.com/rileyhilliard/rr`)
- **License:** MIT License
- **Copyright:** Copyright (c) 2025 Riley Hilliard
- **Usage in MicroCompute:** Adapted `pkg/sshutil`, `internal/errors`, `internal/util`, and remote metrics/locking patterns.

```text
MIT License

Copyright (c) 2025 Riley Hilliard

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
```

## 2. gopsutil (`github.com/shirou/gopsutil/v4`)
- **License:** BSD 3-Clause License
- **Copyright:** Copyright (c) 2014, WAKAYAMA Shirou
- **Usage in MicroCompute:** Cross-platform local CPU, memory, and host profiling.

## 3. pkg/sftp (`github.com/pkg/sftp`)
- **License:** BSD 2-Clause License
- **Copyright:** Copyright (c) 2013, Dave Cheney
- **Usage in MicroCompute:** Pure-Go SFTP file transfer and throughput measurement over SSH.

## 4. Go Standard & Extended Libraries (`golang.org/x/crypto`, `golang.org/x/sys`, `golang.org/x/term`)
- **License:** BSD 3-Clause License
- **Copyright:** Copyright (c) 2009 The Go Authors

## 5. Cobra (`github.com/spf13/cobra`), yaml.v3 (`gopkg.in/yaml.v3`), ssh_config (`github.com/kevinburke/ssh_config`)
- **Licenses:** Apache-2.0 (`cobra`), MIT (`yaml.v3`, `ssh_config`)
