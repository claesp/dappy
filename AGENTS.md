# Repository agent instructions

## Product identity

- The project title is **Dappy**.
- The official byline is **LDAP Directory Manager. Made in Sweden.**
- Use the byline only in selected brand contexts. Do not repeat it on every page.

## Shell safety

- The default interactive shell for this repository is Zsh.
- Do not assign to Zsh special parameter names. In particular, do not use
  `path`, `status`, `pipestatus`, `commands`, `functions`, `options`, `fpath`,
  `cdpath`, `manpath`, `module_path`, or `argv` as working variable names.
- Never repurpose `PATH`, `HOME`, `home`, or `CODEX_HOME`.
- Use descriptive, task-specific names such as `file_path`, `route_name`,
  `command_status`, and `output_file`. In longer shell snippets, prefix temporary
  variables with `dappy_` to reduce the risk of name collisions.
- Use `local` for variables inside shell functions.
- Validate portable shell scripts with both `bash -n` and `zsh -n`.
- If commands unexpectedly become `command not found` partway through a Zsh
  snippet, stop and check whether an assignment changed `path` or `PATH`.
