import * as charts from "./charts.js"

export function Show(p) { return p.Title + ": " + charts.Bar(p.Items.length) }

export function Reset() { console.log("reset") }
