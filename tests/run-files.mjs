import { mkdirSync } from "node:fs";
import { join, resolve } from "node:path";

// The default directory is ignored by Git. A custom directory is optional.
export function runFiles(name, directory = process.env.GOLEM_RUN_DIR) {
  if (!/^[a-zA-Z0-9][a-zA-Z0-9_-]*$/.test(name))
    throw Error("Invalid run name");
  const output = resolve(directory || "runs");
  mkdirSync(output, { recursive: true });
  return (suffix) => join(output, name + suffix);
}
