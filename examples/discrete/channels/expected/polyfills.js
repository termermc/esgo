class GoPanic extends Error {
  constructor(value) {
    super("panic: " + (value?.Error?.() ?? String(value)))
    this.value = value
  }
}

// Takes the first one that still waits from a list of senders or receivers.
function next(list) {
  for (let w; (w = list.shift()); ) {
    if (!w.group?.done) {
      if (w.group) w.group.done = true
      return w
    }
  }
}

export class Chan {
  buffer = []
  senders = []
  receivers = []
  closed = false

  constructor(size, zero) {
    this.size = size
    this.zero = zero
  }

  get length() { return this.buffer.length }

  // Sends a value if that is possible without waiting.
  trySend(value) {
    if (this.closed) throw new GoPanic("send on closed channel")
    const receiver = next(this.receivers)
    if (receiver) receiver.resolve([value, true])
    else if (this.buffer.length < this.size) this.buffer.push(value)
    else return false
    return true
  }

  // Receives a value if that is possible without waiting.
  tryRecv() {
    if (this.buffer.length > 0) {
      const value = this.buffer.shift()
      const sender = next(this.senders)
      if (sender) {
        this.buffer.push(sender.value)
        sender.resolve([])
      }
      return [value, true]
    }
    const sender = next(this.senders)
    if (sender) {
      sender.resolve([])
      return [sender.value, true]
    }
    if (this.closed) return [this.zero(), false]
  }

  send(value) {
    if (this.trySend(value)) return
    return new Promise((resolve, reject) => this.senders.push({ value, resolve, reject }))
  }

  async recv() {
    return this.tryRecv() ?? new Promise((resolve) => this.receivers.push({ resolve }))
  }

  close() {
    if (this.closed) throw new GoPanic("close of closed channel")
    this.closed = true
    for (let w; (w = next(this.receivers)); ) w.resolve([this.zero(), false])
    for (let w; (w = next(this.senders)); ) w.reject(new GoPanic("send on closed channel"))
  }

  async *[Symbol.asyncIterator]() {
    for (;;) {
      const [value, ok] = await this.recv()
      if (!ok) return
      yield value
    }
  }
}
