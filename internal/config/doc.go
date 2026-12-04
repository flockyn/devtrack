// Package config loads and validates the TOML configuration file.
//
// # File
//
// The file is found by platform.FindConfigFile ("config", then
// "config.toml"). [Load] refuses a file that other users can access and
// reports every problem at once in a [*ValidationError], one
// "file:line: key: message" line each. Keys missing from the schema are
// problems too, so a typo never passes silently.
//
// # Secrets
//
// A [Secret] holds either the secret itself or "env:NAME", read from the
// environment variable NAME when the secret is used. [Config.CheckSecrets]
// reports references to unset variables. [Config.Show] and [Config.Masked]
// replace literal secrets with [Mask] and passwords in URLs likewise;
// references are shown as written, since they reveal nothing.
//
// # Plugin sections
//
// [[hosts]], [llm] and [[outputs]] belong to plugins. The core reads only the
// selector key (type, or provider for llm) and checks the rest against the
// [Spec] registered for that plugin with [Register]: allowed keys and their
// [ValueType], required keys and an optional Validate hook. Specs for the
// built-in plugins are registered here; a plugin package may register its
// own spec under the same name to replace it. Keys of type [TypeSecret] are
// masked and checked like any other secret.
package config
