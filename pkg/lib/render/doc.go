// Package render turns a run bundle into the text every surface shows: the
// living Jira comment, the pull request comment, the one-line check summary,
// the Slack message and the verdict JSON. Nothing is read but the bundle and
// the few extra inputs on [Input], so the console, Jira and the pull request
// never disagree, and the same input always gives the same text.
//
// Engine implements ports.Renderer; the templates live in templates/render.
package render
