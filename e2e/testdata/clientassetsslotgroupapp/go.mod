module example.com/no-js-e2e/clientassetsslotgroupapp

go 1.25.0

require (
	github.com/RevoTale/no-js/v2 v2.1.1
	github.com/a-h/templ v0.3.1020
)

require (
	github.com/a-h/parse v0.0.0-20250122154542-74294addb73e // indirect
	github.com/evanw/esbuild v0.28.2 // indirect
	github.com/nicksnyder/go-i18n/v2 v2.6.1 // indirect
	github.com/tdewolff/parse/v2 v2.25.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/mod v0.40.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)

tool (
	github.com/RevoTale/no-js/v2/cmd/no-js
	github.com/RevoTale/no-js/v2/cmd/templgen
)

replace github.com/RevoTale/no-js/v2 => ../../..
