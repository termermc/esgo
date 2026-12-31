import * as ui from "./pkg.termer.net/esgo/example/ui.js"
import { readInt, readList, readObject, readString } from "./polyfills.js"

const canUndo = "undo"
const restoring = "restoring"

function Item_fromJSON(v, m) {
	m ??= { ID: 0, Title: "", Cents: 0, Quantity: 0 }
	v = readObject(v)
	m.ID = readInt(v.ID, m.ID)
	m.Title = readString(v.Title, m.Title)
	m.Cents = readInt(v.Cents, m.Cents)
	m.Quantity = readInt(v.Quantity, m.Quantity)
	return m
}

function Props_fromJSON(v, m) {
	m ??= { Items: [] }
	v = readObject(v)
	if (v.Items !== undefined) {
		m.Items = readList(v.Items, Item_fromJSON)
	}
	return m
}

function removal_stop(r) {
	if (r.timer != null) {
		clearTimeout(r.timer)
		r.timer = null
	}
}

function dollars(cents) {
	let rest = String(cents % 100)
	if (rest.length === 1) {
		rest = "0" + rest
	}
	return "$" + String(Math.trunc(cents / 100)) + "." + rest
}

export function Cart(h) {
	const removed = new Map()
	let failed = false

	const order = []
	for (const item of h.props.Items) {
		order.push(item.ID)
	}

	ui.Handle_Cleanup(h, () => {
		for (const r of removed.values()) {
			removal_stop(r)
		}
		removed.clear()
	})

	const remove = async (ctx, item) => {
		const r = { item, phase: canUndo, timer: null }
		r.timer = setTimeout(() => {
			if ((removed.get(item.ID) ?? null) === r && r.phase === canUndo) {
				removed.delete(item.ID)
				ui.Handle_Update(h)
			}
		}, 2000)
		removed.set(item.ID, r)
		failed = false
		ui.Handle_Update(h)

		const err = await ui.Handle_Submit(h, "DELETE", "/cart/" + String(item.ID), Props_fromJSON, false)
		if (err != null && ctx.Err() == null) {
			removal_stop(r)
			removed.delete(item.ID)
			failed = true
			ui.Handle_Update(h)
		}
	}

	const undo = async (ctx, r) => {
		removal_stop(r)
		r.phase = restoring
		ui.Handle_Update(h)
		const err = await ui.Handle_Submit(h, "PUT", "/cart/" + String(r.item.ID), Props_fromJSON, false)
		removed.delete(r.item.ID)
		failed = err != null
		ui.Handle_Update(h)
	}

	return () => {
		const items = new Map()
		for (const item of h.props.Items) {
			items.set(item.ID, item)
		}
		for (const [id, r] of removed) {
			items.set(id, r.item)
		}
		const visible = []
		let total = 0
		for (const id of order) {
			const item = items.get(id), ok = item !== undefined
			if (!ok) {
				continue
			}
			visible.push(item)
			if (removed.get(id) == null) {
				total += item.Cents * item.Quantity
			}
		}
		if (visible.length === 0) {
			return ui.P(ui.Text("Your cart is empty."))
		}

		return ui.Div(
			ui.If(failed, ui.P(ui.Attr("role", "alert"), ui.Text("Could not save. Try again."))),
			ui.Ul(ui.Map(visible, (item) => {
				const r = removed.get(item.ID) ?? null
				if (r != null) {
					return ui.Li(ui.Key(item.ID),
						ui.Text(item.Title + " removed"),
						ui.If(r.phase === canUndo, ui.Button(
							ui.On("click", async (ctx, e) => { await undo(ctx, r) }),
							ui.Text("Undo"),
						)),
					)
				}
				return ui.Li(ui.Key(item.ID),
					ui.Text(item.Title + " " + dollars(item.Cents)),
					ui.Button(
						ui.On("click", async (ctx, e) => { await remove(ctx, item) }),
						ui.Text("Remove"),
					),
				)
			})),
			ui.P(ui.Text("Total: " + dollars(total))),
		)
	}
}
