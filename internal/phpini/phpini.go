// Package phpini derives the php.ini of every installed PHP version from
// TOML layers: the global layer, config/global.toml, and the layer of each
// version, like config/8.5.toml, laid over the php.ini-development of its
// build. The layers are the source of truth; a php.ini is only ever
// generated from them.
package phpini
