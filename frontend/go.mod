// This go.mod only exists to stop Go tooling (go vet/test ./...) from walking into
// node_modules, where some npm packages ship .go files. The frontend contains no Go code.
module github.com/reeper316099/pathogenexplorer/frontend

go 1.27
