# Working in this repo

- Keep everything inside this folder. No files, sample data, scripts or builds in `/tmp` or the home folder. Use `scratch/` (git-ignored) for throwaway files and test data, keep it under 40 MB, and empty it when you are done. Tests that need a folder use `t.TempDir()` or `scratch/`.
- Build into `bin/` only (`go build -o bin/minicalc ./cmd/minicalc`), and run the program from there.
- This machine is offline. Nothing can be installed or downloaded; `LIBRARIES.md` lists what is here. Only the standard library is available.
- The program is full-screen. To check it without a person at the keyboard, drive it from tests or a script that feeds it keys and reads back the screen as text; never leave it waiting for input.
- Do not read files outside this folder, including saved command output under `~/.local`. If output was cut off, run the command again with less output (`| head`, `| tail`, `| grep`).
- Before every reply ends, `scratch/` must be empty again and nothing you started may still be running: no test, benchmark or program left in the background, and no data files left behind. A file left there, or still being written, spoils the whole session.
