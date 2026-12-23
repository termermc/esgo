export class Chan {
  #buffer = []
  #senders = []
  #receivers = []
  #closed = false

  constructor(size, zero) {
    this.size = size
    this.zero = zero
  }

  get length() { return this.#buffer.length }

  send(value) {
    if (this.#closed) throw new Error("panic: send on closed channel")
    const receiver = this.#receivers.shift()
    if (receiver) {
      receiver([value, true])
    } else if (this.#buffer.length < this.size) {
      this.#buffer.push(value)
    } else {
      return new Promise((resolve, reject) => this.#senders.push({ value, resolve, reject }))
    }
  }

  async recv() {
    if (this.#buffer.length > 0) {
      const value = this.#buffer.shift()
      const sender = this.#senders.shift()
      if (sender) {
        this.#buffer.push(sender.value)
        sender.resolve()
      }
      return [value, true]
    }
    const sender = this.#senders.shift()
    if (sender) {
      sender.resolve()
      return [sender.value, true]
    }
    if (this.#closed) return [this.zero(), false]
    return new Promise((resolve) => this.#receivers.push(resolve))
  }

  close() {
    if (this.#closed) throw new Error("panic: close of closed channel")
    this.#closed = true
    for (const receiver of this.#receivers.splice(0)) receiver([this.zero(), false])
    for (const sender of this.#senders.splice(0)) sender.reject(new Error("panic: send on closed channel"))
  }

  async *[Symbol.asyncIterator]() {
    for (;;) {
      const [value, ok] = await this.recv()
      if (!ok) return
      yield value
    }
  }
}
