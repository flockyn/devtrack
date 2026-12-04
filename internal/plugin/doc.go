// Package plugin is the registry for code host, LLM and output plugins.
//
// # Registry
//
// A plugin is known by its kind (the config section it fills, such as
// config.KindHost) and its name (the section's type, or provider for llm).
// A plugin package calls [Register] from init with a [Def]: the config.Spec
// that checks its section, and New, which builds the plugin from it.
// Register hands the spec to config, which checks the section against it;
// config also rejects names with no spec. [Build] then makes the plugin a
// valid section selects, as the interface its kind defines, such as
// host.Host. A name with a spec but no Def, such as a built-in plugin not
// yet written, passes validation and fails Build.
//
// # Optional interfaces
//
// Each kind's interface holds only what every plugin of that kind does.
// A capability some plugins have, such as a reachability check for hosts
// behind a VPN or questions asked through an interactive output, is a
// separate small interface in the kind's package. A plugin implements it
// when it can; callers test for it with a type assertion and fall back
// when it is missing. With a Reacher interface in package host, say:
//
//	if r, ok := h.(host.Reacher); ok {
//		err = r.Reachable(ctx)
//	}
//
// Adding a capability this way never changes the plugins that lack it.
package plugin
