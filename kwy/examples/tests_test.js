// edit changes files of the app. Each edit is a name, old text, and new text.
const edit = async (...edits) => {
  const res = await fetch("/@edit", { method: "POST", body: JSON.stringify(edits) })
  if (!res.ok) throw new Error(await res.text())
}

// sheets returns the names of the style sheets of package css.
const sheets = () => all("head link[data-sheet]").map((l) => /([^/]+)-[^-]+\.css/.exec(l.href)[1]).filter((n, i, list) => n !== list[i - 1]).join(" ")
const color = (selector) => win().getComputedStyle($(selector)).color
const background = () => win().getComputedStyle(doc().body).backgroundColor

const tests = {
  async server() {
    await fetch("/@hold")
    await open("/albums/blue", true)
    // The recommendations are still loading on the server.
    await until("island works while a frame is loading", () => { button("Likes").click(); return text("header button") !== "Likes: 1" })
    check("fallback", doc().body.textContent.includes("Loading recommendations…"))
    await fetch("/@release")
    await until("streamed frame arrives", () => $("#recommended"))
    check("its template is gone", !$("template[data-frame]") && !doc().body.textContent.includes("Loading recommendations…"))
    const likes = text("header button")

    // Children of an island.
    check("children are hidden at first", !$(".about"))
    await until("disclosure is interactive", () => { if (!$(".about")) button("About").click(); return $(".about") })
    await until("island in children starts", () => { button("Useful").click(); return text(".disclosure > button + p + button") !== "Useful: 0" })
    const useful = button("Useful").textContent
    button("About").click()
    await until("children hide", () => !$(".about"))
    button("About").click()
    await until("children return", () => $(".about"))
    check("their islands keep their state", button("Useful").textContent === useful)
    button("Useful").click()
    await until("and still work", () => button("Useful").textContent !== useful)
    check("text is escaped", text(".about") === "Ten songs about travel.")

    // Reloading a frame.
    await until("island in the streamed frame starts", () => { button("Agree").click(); return button("Agree").textContent !== "Agree: 0" })
    const agree = button("Agree").textContent
    const loads = text(".loads")
    button("Refresh").click()
    await until("frame reloads", () => text(".loads") !== loads)
    check("its island keeps its state", button("Agree").textContent === agree)
    await until("the reload button is ready again", () => !button("Refresh").disabled)

    // A form in a frame.
    const input = $("input[name=text]")
    button("Add").click()
    await pause(50)
    check("the browser does not send an empty form", input.matches(":user-invalid") && !$("#field-text-problem"))
    input.value = " "
    button("Add").click()
    await until("invalid form shows a problem", () => text("#field-text-problem") === "Write something first.")
    check("its input has the focus", doc().activeElement === input && input.getAttribute("aria-invalid") === "true")
    input.value = "Nice <b>& more"
    button("Add").click()
    await until("valid form adds a review", () => text("#reviews li") === "Nice <b>& more")
    check("the problem is gone", !$("#field-text-problem"))
    await until("the form is empty again", () => $("input[name=text]").value === "")
    check("the input is still the same element", $("input[name=text]") === input)
    check("the address did not change", path() === "/albums/blue")
    check("the rest of the page did not change", text("header button") === likes && $(".about"))

    // Navigation.
    all("#recommended a").find((a) => a.textContent === "Kind").click()
    await until("link opens a page", () => text("h1") === "Kind" && path() === "/albums/kind")
    check("without loading it fully", sameDocument())
    check("title", doc().title === "Kind – Shop")
    check("island in the layout keeps its state", text("header button") === likes)
    check("footer", text("footer") === "You are at /albums/kind")
    await until("frames of the new page load", () => $("#recommended a[href='/albums/blue']"))
    check("reviews of the new page", $("#reviews form").getAttribute("action") === "/albums/kind/reviews" && !$("#reviews li"))
    await until("children of the island changed", () => text(".about") === "It sold <many> copies & more.")
    win().history.back()
    await until("back", () => text("h1") === "Blue" && text("#reviews li") === "Nice <b>& more")
    check("still the same document", sameDocument())
    check("state after going back", text("header button") === likes)

    // Loading when visible.
    all("nav a")[0].click()
    await until("home", () => text("h1") === "Albums")
    await pause(200)
    check("the frame below the screen did not load", !$("#time"))
    const bottom = button("At the bottom")
    let listens = false
    bottom.addEventListener = (...args) => { listens = true; win().EventTarget.prototype.addEventListener.apply(bottom, args) }
    await pause(50)
    check("the island below the screen did not start", !listens)
    win().scrollTo(0, 100000)
    await until("the frame loads once visible", () => $("#time"))
    await until("the island starts once visible", () => { bottom.click(); return bottom.textContent !== "At the bottom: 0" })

    // Scroll positions.
    const y = win().scrollY
    check("scrolled down", y > 300)
    all("main li a")[1].click()
    await until("a new page starts at the top", () => text("h1") === "Kind" && win().scrollY === 0)
    win().history.back()
    await until("going back restores the scroll position", () => text("h1") === "Albums" && Math.abs(win().scrollY - y) < 100)
    win().history.forward()
    await until("forward", () => text("h1") === "Kind" && path() === "/albums/kind" && win().scrollY === 0)
    check("still not loaded fully", sameDocument())

    // Links within the page.
    const add = (attributes) => {
      const a = doc().createElement("a")
      for (const [name, value] of Object.entries(attributes)) a.setAttribute(name, value)
      doc().body.append(a)
      return a
    }
    const heading = $("h1")
    add({ href: "#reviews" }).click()
    await until("link to an element", () => win().location.hash === "#reviews")
    await pause(100)
    check("does not load the page", $("h1") === heading && sameDocument())
    win().history.back()
    await until("and back", () => win().location.hash === "" && $("h1") === heading)

    // Clicks that the browser must handle. The listener runs last, and stops them.
    let prevented
    win().addEventListener("click", (e) => { prevented = e.defaultPrevented; e.preventDefault() })
    const stays = (name, attributes, init = {}) => {
      prevented = undefined
      add({ href: "/", ...attributes }).dispatchEvent(new (win().MouseEvent)("click", { bubbles: true, cancelable: true, ...init }))
      check(name + " is left to the browser", prevented === false)
    }
    stays("ctrl+click", {}, { ctrlKey: true })
    stays("a new tab", { target: "_blank" })
    stays("a download", { download: "" })
    stays("another site", { href: "https://example.com/" })
    stays("a FullLoad link", { "data-full-load": "" })
    await pause(50)
    check("and the page stayed", path() === "/albums/kind" && sameDocument())

    check("only loads the fallback if it needs it", usesFallback() === old)

    // Pages of another kind.
    win().location.href = "/@plain"
    await until("other files open normally", () => path() === "/@plain" && !win().seen && doc().body.textContent === "plain")
  },

  // Input from before an island has started. It is below the screen, so only a click
  // on one of its buttons starts it.
  async early() {
    await open("/")
    await pause(200)
    $("#name").value = "Ann"
    $("#name").focus({ preventScroll: true })
    $("#about").value = "Line 1\nLine 2"
    $("#size").value = "l"
    $("#news").checked = true
    $("#blue").checked = true
    check("the island did not start", text("#events") === "" && win().scrollY === 0)
    const name = $("#name")
    let clicks = 0
    doc().addEventListener("click", () => clicks++)
    $("#more b").click()
    $("#more").click()
    check("clicks wait", clicks === 0 && text("#more") === "More: 0")
    await until("clicks arrive", () => text("#more") === "More: 2")
    check("only once", clicks === 2)
    check("events: " + text("#events"), text("#events") === "name input Ann, about input Line 1\nLine 2, about change Line 1\nLine 2, size input l, size change l, news input true, news change true, blue input true, blue change true, ")
    check("the page still has the inputs", $("#name") === name && name.value === "Ann" && $("#about").value === "Line 1\nLine 2")
    check("and what was chosen", $("#size").value === "l" && $("#news").checked && $("#blue").checked && !$("#red").checked)
    check("and the focus", doc().activeElement === name)
    check("unsafe URL", !$("#link").hasAttribute("href") && errors.length > 0)
    errors.length = 0
    $("#more").click()
    await until("later clicks work", () => text("#more") === "More: 3")

    await open("/?again")
    await until("nothing changed", () => { win().scrollTo(0, 100000); $("#more").click(); return text("#more") !== "More: 0" })
    check("so there are no events", text("#events") === "")
    errors.length = 0
    $("#go").click()
    await until("Navigate blocks scripts", () => errors.length > 0)
    check("and does not run them", !win().ran)
    errors.length = 0

    await open("/?submit")
    $("#send").click()
    await until("submit buttons work before the island starts", () => path().startsWith("/?q="))
  },

  async unsafe() {
    await open("/")
    check("on the server", $("#post b").textContent === "Post 1" && $("#post").innerHTML === "<b>Post 1</b> &amp; <i>more</i>")
    const old = $("#preview details")
    old.open = true
    await until("the island started", () => $("[data-started]"))
    button("Late").click()
    await until("a click on its button starts an island", () => text("#late") === "Late1")
    button("Next").click()
    await until("it changes in the browser", () => text("#preview b") === "Version 1")
    check("in place", $("#preview details") === old && old.open)
    check("next to other nodes", text("#preview") === "Before Version 1TextAfter")
    check("in a table", text("#rows tr:nth-child(2) td") === "1" && all("#rows tr").length === 3)
    check("in an image", $("svg circle").namespaceURI === "http://www.w3.org/2000/svg" && $("svg circle").getAttribute("r") === "1")
    button("Next").click()
    await until("again", () => text("#preview b") === "Version 2" && $("svg circle").getAttribute("r") === "2")
    check("without copies", all("#preview details").length === 1 && all("#rows tr").length === 3 && all("circle").length === 1)
    button("Hide").click()
    await until("it goes away", () => text("#preview") === "Before After" && all("#rows tr").length === 2)
    button("Hide").click()
    await until("and comes back", () => text("#preview") === "Before Version 2TextAfter" && text("#rows tr:nth-child(2) td") === "2")
    button("Bad").click()
    await until("marks are reported", () => errors.some((e) => e.includes("unsafe HTML")))
    check("and left out", text("#preview") === "Before After")
    errors.length = 0
    $("#next").click()
    await until("a link changes it", () => text("#post b") === "Post 2" && path() === "/?id=2")
    check("and the island stays", text("#preview") === "Before After")
  },

  async posts() {
    const description = () => all("head meta[name=description]").map((el) => el.content).join()
    const running = () => until("the runtime started", () => {
      const walker = doc().createTreeWalker(doc().body, 128)
      return walker.nextNode().$part
    })
    const home = async () => { await open("/"); await running() }
    // Whether the page shows a comment, at the top of the window.
    const at = (id) => () => win().location.hash === "#c-" + id && $("#c-" + id) && Math.abs($("#c-" + id).getBoundingClientRect().top) < 2
    const marked = (id) => { if (!old) check("CSS knows the comment", win().getComputedStyle($("#c-" + id)).color === "rgb(1, 2, 3)") }
    const send = (id) => { $(id + " input").value = "typed"; $(id + " button").click() }

    await home()
    let entries = win().history.length
    $("#permalink").click()
    await until("a link redirects to a comment", at(2))
    check("without loading fully", sameDocument() && path() === "/post" && win().history.length === entries + 1)
    marked(2)
    win().history.back()
    await until("back", () => text("h1") === "Home" && path() === "/" && win().location.hash === "")
    $("#twice").click()
    await until("a second redirect keeps the fragment", at(1))
    win().history.back()
    await until("back again", () => text("h1") === "Home")
    send("#other")
    await until("a form redirects to a new comment", at(3))
    check("without loading the page fully", sameDocument() && path() === "/post")
    marked(3)

    entries = win().history.length
    send("#new")
    await until("also on the same page", at(4))
    marked(4)
    check("which is not a full load", sameDocument())
    check("the form was sent", $("#new input").value === "" && $("#new [data-unsent]").hidden)

    let loads = Number(text("#loads"))
    send("#whole")
    await until("a form in a frame loads the page again", at(5))
    marked(5)
    check("once", Number(text("#loads")) === loads + 1 && sameDocument())
    check("the form is empty", $("#whole input").value === "" && $("#whole [data-unsent]").hidden)

    loads = text("#loads")
    win().scrollTo(0, 0)
    send("#reply")
    await until("a frame scrolls to the comment", () => $("#c-6") && Math.abs($("#c-6").getBoundingClientRect().top) < 2)
    check("the page stays", text("#loads") === loads && path() === "/post" && win().location.hash === "#c-5" && sameDocument())

    await home()
    $("#loop").click()
    await until("a loop ends", () => errors.some((e) => e.includes("too many redirects")))
    errors.length = 0

    // What the head has for one page.
    await home()
    const others = $("head").querySelectorAll("script, meta").length
    check("nothing for this page", description() === "" && doc().title === "Posts")
    $("#to-post").click()
    await until("a link changes the head", () => description() === "A post" && $("link[rel=canonical]").getAttribute("href") === "/post" && doc().title === "Post")
    check("without a refresh", all("head noscript").length === 1 && !$("meta[http-equiv]"))
    send("#new")
    await until("the form is sent", () => win().location.hash === "#c-7")
    check("without copies", description() === "A post" && all("link[rel=canonical]").length === 1)
    win().history.go(old ? -1 : -2) // only the Navigation API adds an entry for a form that goes to its own page
    await until("it goes away", () => text("h1") === "Home" && description() === "" && !$("link[rel=canonical]") && !$("head noscript"))
    check("and the rest stays", $("head").querySelectorAll("script, meta").length === others && sameDocument())
    await open("/post")
    check("also in HTML", description() === "A post")
    await running()
    const link = doc().createElement("a")
    link.href = "/upload"
    doc().body.append(link)
    link.click()
    await until("from one page to another", () => text("h1") === "Upload" && description() === "An upload" && !$("link[rel=canonical]"))
    await until("with its frame", () => $("#frame")) // or opening the next page would interrupt it

    // Package dom.
    await open("/tools")
    const says = async (id, want) => {
      $("#" + id).click()
      await until(id + " says " + want, () => text("#log") === want)
    }
    await until("a modal dialog", () => $("#ask") && ($("#ask").click(), $("dialog:modal")))
    await says("yes", "closed: yes")
    await says("later", "later")
    $("#ask").click()
    await until("again", () => $("dialog:modal"))
    await says("no", "closed: no")
    await says("dispatch", "a1b2 true false")
    const chosen = new (win().DataTransfer)()
    chosen.items.add(new (win().File)(["x".repeat(300000)], "ü.txt", { type: "text/plain" }))
    $("#files").files = chosen.files
    await says("send", "ü.txt text/plain 300000 true")
    await says("raw", "raw 300000 true")
    await says("text", "text 2 true")
    await says("missing", "status 404 gone")
    await says("broken", "no network")
    $("#slow").click()
    await pause(50)
    await says("stop", "canceled")
    await says("timeout", "too late")

    // The content of <noscript> does nothing, however it got here.
    const files = (id) => new (win().FormData)($(id)).getAll("file").join()
    const quiet = async (name) => {
      await pause(200)
      const frames = await (await fetch("/@frames")).text()
      check(name + ": no frames load, but " + frames, frames === "0" && all("noscript *").length === 0)
    }
    const upload = async (name) => {
      await until(name + ": started", () => $("#frame") && text("#count") === "1")
      await quiet(name)
      check(name + ": no other inputs", ["#page", "#frame", "#island"].every((id) => files(id) === "script"))
      check(name + ": it is text", text("#frame noscript").includes("<p>a &lt; b</p>"))
      $("#count").click()
      await until(name + ": renders again", () => text("#count") === "2" && $("#children"))
      await quiet(name + ", with children")
      check(name + ": no inputs in children", files("#island") === "script")
    }
    await open("/upload")
    await upload("full load")
    await home()
    $("#upload").click()
    await until("link", () => text("h1") === "Upload")
    await upload("link")
  },

  async failures() {
    const expect = async (name, message) => {
      await until("reported: " + name, () => errors.some((e) => e.includes(message)))
      errors.length = 0
    }
    await open("/")
    await until("a component works although a child and Mounted failed", () => { $("#panic").click(); return errors.some((e) => e.includes("in a handler")) })
    errors.length = 0
    check("content after the child is there", text("#last") === "after the others" && text("#child") === "child 0")
    $("#add").click()
    await expect("child", "does not like one")
    check("the child stays, and its parent changes", text("#child") === "child 0" && text("#count") === "1")
    $("#add").click()
    await expect("render", "cannot count to two")
    check("the component stays", text("#count") === "1" && all("#last").length === 1)
    $("#add").click()
    await until("it renders again later", () => text("#count") === "3" && text("#child") === "child 3")
    $("#loop").click()
    await expect("loop", "again and again")
    await pause(50)
    check("it stopped", errors.length === 0 && text("#loops") === "true")
    $("#calm").click()
    await pause(20)
    $("#add").click()
    await until("and still works", () => text("#count") === "4")
    check("no errors", errors.length === 0)

    // Pending.
    const send = (id, value) => { $(id + " input").value = value; $(id + " input").focus(); $(id + " button").click() }
    const pending = () => all("[data-pending]").map((el) => el.id || el.localName).join()
    await fetch("/@hold")
    send("#inside", "a")
    await until("pending", () => pending() === "html,inside")
    check("not slow yet", !$("[data-slow]"))
    $("#inside button").click()
    await until("slow", () => all("[data-slow]").length === 2)
    await fetch("/@release")
    await until("sent once", () => text("#sent") === "Sent 1")
    await until("not pending", () => !$("[data-pending]") && !$("[data-slow]"))
    await pause(50)
    check("and not again", text("#sent") === "Sent 1" && $("#inside input").value === "")

    // Forms that fail.
    const unsent = (id) => { const el = $(id + " [data-unsent]"); return !el.hidden && el.textContent === "Not sent. Try again." }
    await fetch("/@offline")
    check("hidden at first", !unsent("#inside") && !unsent("#whole"))
    send("#inside", "keep")
    await until("a form in a frame was not sent", () => unsent("#inside"))
    check("its text stays", $("#inside input").value === "keep" && !unsent("#whole") && !$("[data-pending]"))
    errors.length = 0
    send("#whole", "this too")
    const y = win().scrollY
    await until("a form of the page was not sent", () => unsent("#whole"))
    await pause(50)
    check("its text stays", $("#whole input").value === "this too" && text("h1") === "Home")
    check("the address did not change: " + path(), path() === "/")
    check("the focus and scroll position stay: " + doc().activeElement.outerHTML, $("#whole").contains(doc().activeElement) && win().scrollY === y)
    check("reported", errors.length > 0)
    errors.length = 0

    // Frames without a connection.
    win().scrollTo(0, 100000)
    await until("the frame did not load", () => errors.length > 0)
    errors.length = 0
    check("the fallback stays", $("#loading"))
    await fetch("/@online")
    win().dispatchEvent(new Event("online"))
    await until("it loads once there is a connection", () => text("#late")?.startsWith("Late"))

    // Errors from the server.
    send("#inside", "fail")
    await until("an error keeps the form", () => unsent("#inside"))
    check("and its text", $("#inside input").value === "fail" && !$("#failed"))
    await expect("status", "500")
    send("#inside", "b")
    await until("trying again works", () => text("#sent") === "Sent 2" && !unsent("#inside"))
    send("#whole", "c")
    await until("also for the page", () => text("h1") === "Other" && path() === "/other")
    check("in the same document", sameDocument() && !$("[data-pending]"))
    win().history.back()
    await until("back", () => text("h1") === "Home")
    errors.length = 0 // the island started again
  },

  async leaving() {
    const send = (id) => { $(id + " input").value = "typed"; $(id + " button").click() }
    const answered = async (id) => {
      let done = false
      $(id).addEventListener("sent", () => { done = true })
      send(id)
      await until(id + " has a response", () => done && !$("[data-pending]"))
    }
    const quiet = (id) => check(id + " counts as sent", $(id + " [data-unsent]").hidden)

    // Until then, the browser follows links and sends forms itself.
    // In an iframe that is still loading, going to another page adds no history entry.
    const running = () => until("the page loaded, and the runtime started", () => {
      if (doc().readyState !== "complete") return false
      const walker = doc().createTreeWalker(doc().body, 128)
      return walker.nextNode().$part
    })
    await open("/leaving")
    await running()
    const height = win().history.length
    await answered("#kept")
    check("204 keeps the frame and the form", text("#box") === "Box" && $("#kept input").value === "typed")
    quiet("#kept")
    await answered("#emptied")
    check("205 empties the form", text("#box") === "Box" && $("#emptied input").value === "")
    quiet("#emptied")
    check("no history entries", win().history.length === height && path() === "/leaving")
    await answered("#kept-page")
    await until("204 for a page keeps the address", () => path() === "/leaving")
    check("and the page", text("h1") === "Leaving" && $("#kept-page input").value === "typed")
    quiet("#kept-page")
    let changed = false
    new (win().MutationObserver)(() => { changed ||= $("html").hasAttribute("data-pending") }).observe($("html"), { attributes: true })
    $("#link-kept").click()
    await until("a link loads", () => changed && !$("[data-pending]"))
    await until("also for a link", () => path() === "/leaving" && text("h1") === "Leaving")

    send("#sign-in")
    await until("a form in a frame redirects the page", () => text("h1") === "Sign in" && path() === "/sign-in?from=form")
    check("without loading fully", sameDocument() && !$("#box"))
    win().history.back()
    await until("back to the form", () => text("h1") === "Leaving" && path() === "/leaving")
    send("#shown")
    await until("a form in a frame shows a page", () => text("h1") === "Shown" && path() === "/leave?to=shown")
    check("without loading fully", sameDocument() && !$("#box"))
    win().history.back()
    await until("back to the form again", () => text("h1") === "Leaving" && path() === "/leaving" && $("#link"))
    $("#link").click()
    await until("a link in a frame shows a page", () => text("h1") === "Members only" && path() === "/members")
    win().history.back()
    await until("back to the link", () => text("h1") === "Leaving" && path() === "/leaving")

    for (const url of ["/lazy-expired", "/late-expired", "/expired"]) {
      await open("/other")
      await running()
      const link = doc().createElement("a")
      link.href = url
      doc().body.append(link)
      const before = win().history.length
      link.click()
      await until(url + " goes to another page", () => text("h1") === "Sign in" && path() === "/sign-in")
      check("as one history entry", sameDocument() && win().history.length === before + 1)
      win().history.back()
      await until("so that back works", () => text("h1") === "Other" && path() === "/other")
    }
    const leave = async () => {
      frame.src = "about:blank"
      await until("leave", () => win().location.href === "about:blank")
    }
    await leave()
    frame.src = "/late-expired"
    await until("a frame that follows its page", () => text("h1") === "Sign in" && path() === "/sign-in")

    await leave()
    await open("/late-failed", true)
    await fetch("/listening")
    await until("the error is there", () => text("#failed") === "Failed")
    await until("and is reported", () => errors.some((e) => e.includes("/fails failed with status 500")))
    check("a late frame without content keeps its fallback", $("#fallback"))
    errors.length = 0

    // The iframe is then on another site, which this page cannot see.
    const gone = () => { try { return !win().location.href } catch { return true } }
    for (const id of ["#elsewhere", "#elsewhere-page"]) {
      await open("/leaving")
      await running()
      send(id)
      await until(id + " goes to another site", gone)
      history.back()
      await until("and back to the form", () => path() === "/leaving" && text("h1") === "Leaving")
      await leave()
    }
    await open("/other")
  },

  // Pages stay in the history, also if they were still loading and the user did not click
  // just now. This needs a tab, because browsers treat iframes differently.
  // Forms for the whole page are missing here: the browser adds their entry when they are
  // sent, and only if a user does it.
  async stillLoading() {
    // Browsers without the Navigation API replace the entry when going to another site.
    const here = ["#sign-in button", ".leave[data-to='/other']"], elsewhere = ["#elsewhere button", ".leave[data-to^=http]"]
    for (const button of old ? here : [...here, ...elsewhere]) {
      const tab = window.open("/leaving?slow=" + encodeURIComponent(button)) // or it would wait for the last one
      const find = (selector) => tab.document.querySelector(selector)
      await until("the runtime started", () => {
        const walker = tab.document.createTreeWalker(tab.document.body, 128)
        return walker.nextNode().$part && find(button) && (!old || tab.history.scrollRestoration === "manual")
      })
      await pause(200) // the islands start
      const before = tab.history.length
      check("the page is still loading", tab.document.readyState === "loading")
      find(button).click()
      if (here.includes(button)) {
        await until("another page of the site", () => ["Sign in", "Other"].includes(find("h1").textContent))
        check(button + " adds an entry", tab.history.length === before + 1)
      } else {
        await until("another site", () => { try { return !tab.location.href } catch { return true } })
        tab.location = "/other" // only a page of this site can be asked for the length
        await until("back on this site", () => tab.location.pathname === "/other")
        check(button + " adds an entry", tab.history.length === before + 2)
      }
      tab.close()
    }
    await open("/other")
  },

  async forms() {
    await open("/live")
    const input = () => $("#field-name"), problem = (name) => text(`#field-${name}-problem`)
    const type = (el, value) => { el.focus(); doc().execCommand("selectAll"); doc().execCommand("insertText", false, value) }
    await until("the island started", () => { button("Add").click(); return problem("name") })
    check("the browser says what is wrong: " + problem("name"), problem("name") === input().validationMessage && doc().activeElement === input())
    const first = input()
    type(input(), "ax")
    await until("a rule from Check", () => problem("name") === "No x, please.")
    button("Add").click()
    await pause(50)
    check("which keeps it from being sent", text("#names") === "")
    type(input(), "Ann")
    await until("solved while typing", () => !problem("name"))
    type($("#field-age"), "3")
    check("not before leaving the field", !problem("age"))
    input().focus()
    await until("after leaving the field", () => problem("age") === $("#field-age").validationMessage)
    type($("#field-age"), "30")
    const met = $("#field-met")
    const pick = (value) => { met.value = value; for (const kind of ["input", "change"]) met.dispatchEvent(new (win().Event)(kind, { bubbles: true })) }
    pick("1999-12-31")
    await until("a rule for dates", () => problem("met") && problem("met") === met.validationMessage)
    pick("2024-02-29")
    await until("Check gets the date", () => problem("met") === "Not on 2024-02-29.")
    pick("2024-03-01")
    await until("a valid date", () => !problem("met"))
    $("#field-news").click()
    await fetch("/@hold")
    button("Add").click()
    await until("the island knows that it is being sent", () => text("#sending") === "Adding Ann…")
    await fetch("/@release")
    await until("sent", () => text("#names") === "Ann" && !$("#sending"))
    await until("the form is empty", () => input().value === "" && $("#field-age").value === "" && !$("#field-news").checked)
    check("the island is the same", input() === first && !problem("name"))
    for (const round of [1, 2]) {
      type(input(), "Bob")
      button("Add").click()
      await until("a problem from the server " + round, () => problem("name") === "Bob is here already.")
      check("the text stays, and has the focus", input().value === "Bob" && doc().activeElement === input() && !$("#sending"))
      type(input(), "Bo")
      await until("and goes away", () => !problem("name"))
    }
    await fetch("/@offline")
    button("Add").click()
    await until("not sent", () => !$("[data-unsent]").hidden && !$("#sending"))
    check("the text stays", input().value === "Bo")
    await fetch("/@online")
    errors.length = 0
    button("Add").click()
    await until("sent again", () => text("#names") === "Ann Bo" && input().value === "")
    check("in the same document", sameDocument() && path() === "/live")

    // The frame's URL, as a page.
    await open("/live/form")
    await until("the page around it", () => text("h1") === "Live" && text("#names") === "Ann Bo")

    // Without an island.
    await open("/")
    $("#order-name").value = "taken"
    $("#order-count").value = "1e0"
    $("#order-size").value = "large"
    $("#order-agree").click()
    await until("the runtime started", () => win().performance.getEntriesByType("resource").length > 0)
    await pause(200)
    button("Order").click()
    await until("a problem", () => text("#order-name-problem") === "That name is taken.")
    check("values stay", $("#order-name").value === "taken" && $("#order-size").value === "large" && $("#order-agree").checked)
    await until("focus", () => doc().activeElement === $("#order-name"))
    $("#order-name").value = "Al"
    button("Order").click()
    await until("done", () => text("#done") === '"Al" "" "" 1 0 "large" "" [] "" true')
    check("in the same document", sameDocument())

    // Whatever the browser accepts, the server must too.
    await open("/manual")
    let accepted = 0
    const values = {
      name: ["abcdefghij", "\u{1F600}\u{1F600}\u{1F600}\u{1F600}\u{1F600}", "é".repeat(10)],
      email: ["a@b", "a.b+c@d-e.example", "a@b..c", "a b@c", "@c", "a@-b", "o'neil@x.y", "a@b_c", " a@b "],
      note: ["abc", "a\nb", "\u{1F600}a"], // browsers accept shorter ones from scripts
      count: ["1", "5", "6", "1.0", "1e0", "2.5", "-1", "05", "0.5e1"],
      weight: ["0.5", ".5", "0.4", "1e-1", "5e-1", "123456789.123"],
      code: ["a-b"],
    }
    for (const [name, list] of Object.entries(values)) {
      for (const value of list) {
        const el = $("#order-" + name), old = el.value
        el.focus()
        el.select()
        doc().execCommand("insertText", false, value)
        if (el.validity.valid && el.value) {
          accepted++
          $("#order-name").value ||= "x"
          const data = new URLSearchParams(new (win().FormData)($("form")))
          data.set("agree", "on")
          data.set("size", "small")
          const res = await win().fetch("/manual", { method: "POST", body: data })
          const html = new DOMParser().parseFromString(await res.text(), "text/html")
          check(`${name} ${JSON.stringify(value)}: ${html.querySelector(`#order-${name}-problem`)?.textContent}`, html.querySelector("#done"))
        }
        el.value = old
      }
    }
    check("many were accepted: " + accepted, accepted > 15)
  },

  async static() {
    await open("/albums/blue/")
    await until("frames are in the page", () => $("#recommended") && $("#reviews"))
    await until("island works", () => { button("Likes").click(); return text("header button") !== "Likes: 1" })
    const likes = text("header button")
    all("#recommended a").find((a) => a.textContent === "Low").click()
    await until("link opens a page", () => text("h1") === "Low")
    check("without loading it fully", sameDocument())
    check("state", text("header button") === likes)
    all("nav a")[0].click()
    await until("home", () => text("h1") === "Albums")
    win().scrollTo(0, 100000)
    await until("lazy frame loads from its own file", () => $("#time"))
    check("without the layout of that file", all("header").length === 1)
  },

  async browser() {
    await open("/server/a1")
    await until("deep link", () => text("h1") === "Attic")
    check("title", doc().title === "Attic")
    check("loading text is gone", !doc().body.textContent.includes("Loading…"))
    await until("frame has content from a route", () => all("#users li").length === 2)
    check("current link", text("[aria-current]") === "● Attic")
    $("details").open = false
    const list = $("aside ul")

    button("Disconnect").click()
    await until("shared state changes the page and the sidebar", () => button("Connect") && text("[aria-current]") === "○ Attic")

    all("aside a")[1].click()
    await until("another server", () => text("h1") === "Basement" && all("#users li").length === 1)
    check("address", path() === "/server/b2")
    check("the sidebar stays", $("aside ul") === list && $("details").open === false)
    $("#users a").click()
    await until("parameters are decoded", () => text("#path") === "cy: music/a b.mp3")

    all("header a").find((a) => a.textContent === "Search").click()
    await until("mounted runs after the page is there", () => doc().activeElement === $("input[name=q]"))
    $("input[name=q]").value = "b"
    button("Search").click()
    await until("GET form", () => path() === "/search?q=b" && text("#results") === "bo @ Attic")
    $("input[name=q]").value = "n"
    button("Search").click()
    await until("another search", () => text("#results") === "ann @ Attic")
    win().history.back()
    await until("back changes the input", () => text("#results") === "bo @ Attic" && $("input[name=q]").value === "b")

    all("header a").find((a) => a.textContent === "Add").click()
    await until("form page", () => $("input[name=name]"))
    button("Create").click()
    await until("error of an action", () => text("[role=alert]") === "a server needs a name")
    errors.length = 0 // it was reported
    win().history.back()
    await until("back to a page before the error", () => $("input[name=q]") || $("input[name=name]"))
    all("header a").find((a) => a.textContent === "Add").click()
    await until("form page again", () => $("input[name=name]"))
    $("input[name=name]").value = "Garage"
    button("Create").click()
    await until("redirect after POST", () => text("h1") === "Garage" && path() === "/server/garage")
    check("the sidebar has it", all("aside li").length === 3)
    all("aside a")[0].click()
    await until("navigation after a redirect", () => text("h1") === "Attic")

    const link = doc().createElement("a")
    link.href = "/nowhere"
    $("main").append(link)
    link.click()
    await until("unknown path", () => text("h1") === "Not found")

    const go = (url) => {
      const link = doc().createElement("a")
      link.href = url
      $("main").append(link)
      link.click()
    }
    go("/profile")
    await until("a frame redirects the page", () => text("h1") === "Sign in" && path() === "/sign-in" && $("aside"))
    win().history.back()
    await until("back skips it", () => text("h1") === "Not found")
    go("/framed-terms")
    await until("a frame shows a page", () => text("h1") === "Terms" && path() === "/terms" && all("aside").length === 1)
    go("/nothing")
    await until("a page without content changes nothing", () => path() === "/terms" && !$("[data-pending]"))
    await pause(50)
    check("and the address stays", text("h1") === "Terms" && path() === "/terms")
    check("nothing loaded fully", sameDocument())
    go("/help")
    await until("another site", () => { try { return !win().location.href } catch { return true } })
    frame.src = "/"
    await until("return", () => text("h1") === "Welcome")
  },

  async mixed() {
    await open("/")
    await until("static content", () => text("h1") === "Home")
    await until("the frame gets its content from a route in the page", () => text("#visits") === "Visit 1")
    all("header a")[1].click()
    await until("page from a file", () => text("h1") === "About" && path() === "/about/")
    const description = () => all("meta[name=description]").map((el) => el.content).join()
    check("with its head", description() === "About")
    await until("its island works", () => { button("Toggle").click(); return $("[aria-pressed=true]") })
    all("header a")[2].click()
    await until("page from a route", () => text("h1") === "Account" && path() === "/account")
    check("with its own head", description() === "Account")
    button("Toggle").click()
    await until("its component works", () => $("[aria-pressed=true]"))
    check("one layout", all("header").length === 1)
    all("header a")[0].click()
    await until("back to a file", () => text("h1") === "Home" && text("#visits") === "Visit 2")
    check("without a head", description() === "")

    // Routes in the browser that redirect to files.
    const go = (url) => {
      const link = doc().createElement("a")
      link.href = url
      doc().body.append(link)
      link.click()
    }
    go("/old")
    await until("a route redirects to a file", () => text("h1") === "About" && path() === "/about/")
    for (const [from, to] of [["/account-part", "/account"], ["/old-part", "/about/"]]) {
      go("/")
      await until("home again", () => text("h1") === "Home" && path() === "/")
      go(from)
      await until(from + " redirects to a part of a page", () => path() === to && win().location.hash === "#part" && $("#part") && Math.abs($("#part").getBoundingClientRect().top) < 2)
    }
    go("/framed")
    await until("also in a frame", () => text("#framed h1") === "About" && path() === "/framed")
    go("/form")
    await until("a page with forms", () => text("h1") === "Form")
    $("#page button").click()
    await until("a form redirects to a file", () => text("h1") === "About" && path() === "/about/")
    go("/form")
    await until("it was handled once", () => text("#saved") === "1")
    $("#inside button").click()
    await until("a form in a frame does too", () => all("h1")[1]?.textContent === "About" && path() === "/form")
    check("nothing loaded fully", sameDocument())

    // The form was handled, although the file does not load.
    let sent = 0
    $("#inside").addEventListener("sent", () => sent++)
    await fetch("/@offline")
    $("#inside button").click()
    await until("reported", () => errors.length > 0)
    await until("a handled form counts as sent", () => sent === 1)
    check("and does not ask to send it again", $("#inside [data-unsent]").hidden)
    errors.length = 0
    await fetch("/@online")
    all("header a")[0].click()
    await until("back to a file again", () => text("h1") === "Home")
    await fetch("/@deploy")
    all("header a")[1].click()
    await until("a new version of the site loads fully", () => text("h1") === "About" && path() === "/about/" && !sameDocument())
  },

  // The code of islands changes while the page is open.
  async hotIslands() {
    const file = "examples/shop/islands/islands.go"
    await open("/albums/blue")
    await until("island works", () => { button("Likes").click(); return Number(text("header button").slice(7)) > 2 })
    const count = () => text("header button").replace(/\D/g, "")
    const likes = count()
    await until("disclosure is interactive", () => { if (!$(".about")) button("About").click(); return $(".about") })
    await until("island in children starts", () => { button("Useful").click(); return text(".disclosure > button + p + button") !== "Useful: 0" })
    const useful = button("Useful").textContent.slice(8)

    await edit([file, `Label+": "`, `Label+" = "`])
    await until("render changes", () => text("header button") === "Likes = " + likes)
    check("everywhere", button("Useful").textContent === "Useful = " + useful && button("Agree"))
    button("Likes").click()
    await until("it still works", () => text("header button") === "Likes = " + (Number(likes) + 1))
    await edit([file, "count++", "count += 100"])
    await pause(300)
    button("Likes").click()
    await until("handlers change", () => count() === String(Number(likes) + 101))
    await edit([file, "Text(h.Props().Title)", `Text("» " + h.Props().Title)`])
    await until("children stay", () => button("» About") && button("Useful").textContent === "Useful = " + useful && $(".about"))

    await edit([file, "count += 100", "count += lots"])
    await until("errors are shown", () => text("#esgo-errors")?.includes("undefined: lots"))
    await edit([file, "count += lots", "count += lots()"], [file, "// Counter counts", "func lots() int { return 1000 }\n\n// Counter counts"])
    await until("and removed", () => !$("#esgo-errors"))
    const before = Number(count())
    button("Likes").click()
    await until("a new function works", () => count() === String(before + 1000))
    check("without loading the page", sameDocument())

    // Its code is not loaded yet, and must have the same version as the rest.
    all("header a")[0].click()
    await until("another page", () => text("h1") === "Albums" && sameDocument())
    check("the state is still there", count() === String(before + 1000))
    $(".tall ~ button").scrollIntoView()
    await until("an island that loads later has the new code", () => { all("button").at(-1).click(); return all("button").at(-1).textContent === "At the bottom = 1000" })

    await edit([file, "count := h.Props().Initial", "count := h.Props().Initial + 5"])
    await until("other state starts again", () => text("header button") === "Likes = 6" && sameDocument())
    await edit([file, "type DisclosureProps struct {", "type DisclosureProps struct {\n\tMore int"])
    await until("other types load the page again", () => !sameDocument() && text("header button") === "Likes = 6")
  },

  // The app has a mistake when the page opens.
  async hotBroken() {
    await open("/server/a1", true)
    await until("errors are shown", () => text("#esgo-errors")?.includes("undefined: mistake"))
    await edit(["examples/friends/browser/main.go", "mistake", "state"])
    await until("the app starts once they are fixed", () => text("h1") === "Attic" && !$("#esgo-errors"))
    if (old) await until("the fallback starts", usesFallback)
  },

  // The code of a server changes, with the command kwy dev.
  async dev() {
    const app = "examples/shop/app/app.go"
    const islands = "examples/shop/islands/islands.go"
    await open("/albums/blue")
    await until("island works", () => { button("Likes").click(); return text("header button") !== "Likes: 1" })
    const likes = text("header button")
    await until("disclosure is interactive", () => { if (!$(".about")) button("About").click(); return $(".about") })
    $("input[name=text]").value = "typed"

    await edit([app, "H1(Text(a.title))", `H1(Text(a.title + "!"))`])
    await until("the page changes", () => text("h1") === "Blue!")
    check("islands keep their state", text("header button") === likes && $(".about"))
    check("typed text stays", $("input[name=text]").value === "typed")
    check("without loading the page", sameDocument())
    await edit([app, "Ten songs about travel.", "Nine songs."], [app, "max-width: 40rem", "max-width: 41rem"], [app, `Title: "Shop"`, `Title: "Store"`])
    await until("children of an island change", () => text(".about") === "Nine songs.")
    await until("so does the head", () => win().getComputedStyle(doc().body).maxWidth === "656px" && all("head link[data-sheet]").length === 2)

    await edit([app, "H1(Text(a.title", "H1(Text(b.title"])
    await until("errors are shown", () => text("#esgo-errors")?.includes("undefined: b"))
    check("the old server still answers", (await (await fetch("/albums/kind")).text()).includes("Kind!"))
    await edit([app, "H1(Text(b.title", "H2(Text(a.title"])
    await until("and removed", () => !$("#esgo-errors") && text("main h2") === "Blue!")

    await edit([islands, `Label+": "`, `Label+" = "`])
    await until("the browser's code changes", () => text("header button") === likes.replace(": ", " = "))
    // The server renders islands too, so it follows.
    await until("the server follows", () => win().fetch("/").then((r) => r.text()).then((t) => { win().found = t.includes("Likes = 1") }) && win().found)

    const label = "func Shout(h *Handle[CounterProps]) Render {\n\tn := 0\n\treturn func() Node { return Button(ID(\"shout\"), On(\"click\", func(ctx context.Context, e dom.Event) { n++; h.Update() }), Text(\"Shout \"+strconv.Itoa(n))) }\n}\n\n"
    await edit([islands, "type DisclosureProps", label + "type DisclosureProps"],
      [app, "H1(Text(\"Albums\"))", "H1(Text(\"Albums\")), Island(islands.Shout, islands.CounterProps{})"],
      [app, "H2(Text(a.title", "Island(islands.Shout, islands.CounterProps{}), H1(Text(a.title"])
    await until("a new island works", () => { $("#shout").click(); return text("#shout") !== "Shout 0" })

    // A server that does not start.
    await edit([app, "(*Shop, error) {", "(*Shop, error) {\n\treturn nil, errors.New(\"no database\")"])
    await until("the reason is shown", () => text("#esgo-errors")?.includes("no database"))
    check("other pages show it too", (await (await fetch("/")).text()).includes("no database"))
    frame.src = "about:blank"
    await until("leave", () => win().location.href === "about:blank")
    frame.src = "/albums/kind"
    await until("a page that opens now shows it", () => text("#esgo-errors")?.includes("no database"))
    await edit([app, "\treturn nil, errors.New(\"no database\")\n", ""])
    await until("the page loads once it works", () => text("h1") === "Kind!" && !$("#esgo-errors"))
    if (old) await until("the fallback starts", usesFallback)
    const names = await (await fetch("/api/albums")).json()
    check("other routes work", names.join() === "Blue,Kind,Low")
  },

  // The same with the interpreter, and what only it can do.
  async devYaegi() {
    const app = "examples/shop/app/app.go"
    await tests.dev()
    const add = async (review) => {
      $("#reviews input[name=text]").value = review
      button("Add").click()
      await until("the review is there", () => all("#reviews li").at(-1)?.textContent === review)
    }
    await until("reviews load", () => $("#reviews input[name=text]"))
    await add("good")
    win().kept = true
    await until("the island works", () => { button("Likes").click(); return text("header button") !== "Likes = 1" })
    const likes = text("header button")
    await edit([app, `Text("Recommended")`, `Text("Similar"+dots())`], [app, "type review struct", `func dots() string { return strings.Repeat(".", 3) }\n\ntype review struct`])
    await until("a new function works", () => text("#recommended h2") === "Similar...")
    check("the server keeps its state", all("#reviews li").length === 1)
    await edit([app, `a.Get("/time", s.time)`, `a.Get("/time", s.time)\n\ta.Get("/new", func(*Context) (Node, error) { return H1(Text("New")), nil })`])
    await until("a new route works", () => win().fetch("/new").then((r) => r.text()).then((t) => { win().found = t.includes("<h1>New") }) && win().found)
    check("and the server still has its state", (await (await fetch("/albums/kind/reviews")).text()).includes("good"))
    // This needs another process, but not another program, and the next one does.
    await edit([app, "loads   int", "loads   int\n\tvisits  int"], [app, "s.loads++", "s.visits += 5"], [app, "strconv.Itoa(s.loads)", "strconv.Itoa(s.visits)"])
    await until("types can change", () => text(".loads") === "Loaded 5 times")
    await until("which loses the state", () => $("#reviews") && all("#reviews li").length === 0)
    await edit([app, `\t"net/http"\n`, `\t"net/http"\n\t"path"\n`], [app, "strconv.Itoa(s.visits)", `path.Join("a", strconv.Itoa(s.visits))`])
    await until("imports can change", () => text(".loads") === "Loaded a/5 times")
    check("islands kept their state", text("header button") === likes && win().kept)
  },

  // The Content-Security-Policy does not allow eval.
  async hotStrict() {
    await open("/server/a1")
    await until("page", () => text("h1") === "Attic")
    await edit(["examples/friends/app/app.go", `Text("Friends")`, `Text("Pals")`])
    await until("the page loads again", () => !sameDocument() && text("header a") === "Pals")
    check("and the reason is logged", errors.length === 1 && errors[0].includes("update failed"))
    errors.length = 0
    if (old) await until("the fallback starts", usesFallback)
  },

  // The routes of an app that runs in the browser change.
  async hotRoutes() {
    const file = "examples/friends/app/app.go"
    await open("/server/a1")
    await until("page", () => text("h1") === "Attic" && all("#users li").length === 2)
    button("Disconnect").click()
    await until("state", () => button("Connect"))
    $("details").open = false
    await edit([file, `label := "Connect"`, `label := "Join"`])
    await until("component", () => button("Join") && text("[aria-current]") === "○ Attic")
    await edit([file, `Text("Friends")`, `Text("Pals")`])
    await until("layout", () => text("header a") === "Pals")
    await edit([file, `return Li(A(Href("/browse/`, `return Li(Text("- "), A(Href("/browse/`])
    await until("content of a frame", () => text("#users li") === "- ann")
    check("state stays", button("Join") && $("details").open === false)

    all("header a").find((a) => a.textContent === "Search").click()
    await until("search", () => $("input[name=q]"))
    $("input[name=q]").value = "typed"
    await edit([file, "\treturn a\n}", `\ta.Get("/new", func(c *Context) (Node, error) { return H1(Text("A new route")), nil })\n\treturn a\n}`],
      [file, `Text("Add")`, `Text("Plus")`])
    await until("the page changes", () => all("header a").some((a) => a.textContent === "Plus"))
    check("typed text stays", $("input[name=q]").value === "typed")
    win().eval(`document.querySelector("header a").href = "/new"`)
    all("header a")[0].click()
    await until("a new route works", () => text("h1") === "A new route" && path() === "/new")

    // The result of a form stays.
    await edit([file, `Href("/create")`, `Href("/create")`])
    all("header a").find((a) => a.textContent === "Plus").click()
    await until("form", () => $("input[name=name]"))
    button("Create").click()
    await until("problem", () => text("[role=alert]") === "a server needs a name")
    errors.length = 0 // it is reported
    await edit([file, `"○ "`, `"◌ "`])
    await until("only components change", () => $("aside").textContent.includes("◌ Attic"))
    await pause(100)
    check("the problem is still there", text("[role=alert]") === "a server needs a name")
    check("without loading the page", sameDocument())
  },

  // Pages and frames wait for their style sheets, and nothing is without styles meanwhile.
  async styles() {
    await open("/")
    await until("only the sheets of the page", () => sheets() === "styles panel") // the island's too
    await until("global styles", () => color("h1") === "rgb(1, 2, 3)" && background() === "rgb(1, 1, 1)")
    await until("the island works", () => { if (!$(".panel")) button("Panel").click(); return $(".panel") })
    check("with styles", color(".panel") === "rgb(22, 23, 24)")

    await fetch("/@hold")
    all("nav a")[1].click()
    await until("another sheet starts loading", () => sheets() === "styles panel editor")
    await pause(100)
    check("the page waits for it", text("h1") === "Home")
    await fetch("/@release")
    await until("and then changes", () => text("h1") === "Editor")
    check("with styles", color("h1") === "rgb(4, 5, 6)")
    check("another sheet can change the global one", color("p") === "rgb(10, 11, 12)")
    check("a class can style the page", background() === "rgb(7, 8, 9)")

    all("nav a")[0].click()
    await until("back home", () => text("h1") === "Home")
    check("the other sheet has no effect", color("h1") === "rgb(1, 2, 3)" && background() === "rgb(1, 1, 1)" && sheets() === "styles panel editor")

    await fetch("/@hold")
    $("#open").click()
    await until("a frame's sheet starts loading", () => sheets().endsWith("box"))
    await pause(100)
    check("the frame waits for it", !$(".box"))
    await fetch("/@release")
    await until("and then changes", () => $(".box"))
    check("with styles", color(".box") === "rgb(16, 17, 18)")
    check("without loading the page", sameDocument())

    // New versions.
    await fetch("/@deploy")
    $("#open").click()
    await until("a frame brings a new version of a sheet", () => color("h1") === "rgb(50, 50, 50)")
    await until("which replaces the old one", () => sheets() === "styles panel editor box" && all("link[data-sheet]").filter((l) => l.href.includes("styles")).length === 1)
    check("without loading the page", sameDocument())

    // A frame that follows the page, and has another one that does too.
    await fetch("/@late")
    await fetch("/@hold")
    await open("/late", true)
    check("the frame is not there yet", sheets() === "styles" && text("main p") === "Loading…")
    await fetch("/@ready")
    await until("its sheet starts loading", () => sheets() === "styles late")
    await pause(100)
    check("the frame waits for it", text("main p") === "Loading…")
    await fetch("/@release")
    await until("and then shows", () => $(".late"))
    check("with styles", color(".late") === "rgb(13, 14, 15)")
    await until("so does the one in it", () => $(".box") && color(".box") === "rgb(16, 17, 18)")

    await open("/vendor")
    await until("other rules", () => color(".cm-line") === "rgb(19, 20, 21)")
  },

  async stylesStatic() {
    await open("/")
    await until("sheets", () => sheets() === "styles panel" && color("h1") === "rgb(1, 2, 3)")
    await until("the island works", () => { if (!$(".panel")) button("Panel").click(); return $(".panel") })
    $("#open").click()
    await until("a frame with another file", () => $(".box") && color(".box") === "rgb(16, 17, 18)")
    all("nav a")[1].click()
    await until("a page with another file", () => text("h1") === "Editor")
    check("with styles", color("h1") === "rgb(4, 5, 6)")
    check("without loading it fully", sameDocument())
  },

  // An app without a server, with code that loads later.
  async stylesBrowser() {
    await open("/", true)
    await until("page", () => $("h1"))
    check("which has styles at once", color("h1") === "rgb(1, 2, 3)" && color(".side") === "rgb(28, 29, 30)" && sheets() === "styles side")
    await fetch("/@hold")
    button("More").click()
    await until("the sheet loads with the code", () => sheets() === "styles side heavy")
    await pause(100)
    check("the component waits for it", !$(".chart"))
    await fetch("/@release")
    await until("and then changes", () => $(".chart"))
    check("with styles", color(".chart") === "rgb(25, 26, 27)")

    await open("/", true)
    await until("page", () => $("h1"))
    all("a")[0].click()
    await until("a route loads code and a sheet", () => $(".chart") && !$("h1"))
    check("with styles", color(".chart") === "rgb(25, 26, 27)" && sheets() === "styles side heavy" && sameDocument())
  },

  // CSS changes during development.
  async hotStyles() {
    const islands = "examples/shop/islands/islands.go"
    await open("/albums/blue")
    await until("island works", () => { button("Likes").click(); return Number(text("header button").slice(7)) > 2 })
    const likes = text("header button")
    const border = () => win().getComputedStyle($("header button")).borderTopWidth
    check("with styles", border() === "1px")
    $("input[name=text]").value = "typed"
    await edit([islands, "border: 1px solid", "border: 3px solid"])
    await until("CSS changes", () => border() === "3px")
    check("the island keeps its state", text("header button") === likes)
    await until("the old sheet is gone", () => all("link[data-sheet]").length === 2)
    await edit([islands, "border: 3px solid var(--accent);", "border: 3px solid var(--accent); }"])
    await until("mistakes are shown", () => text("#esgo-errors")?.includes("there is a } without a {"))
    check("with the last good styles", border() === "3px")
    await edit([islands, "border: 3px solid var(--accent); }", "border: 4px solid var(--accent);"])
    await until("and fixed", () => border() === "4px" && !$("#esgo-errors"))

    // A new class, in a component that keeps its state.
    await edit([islands, "var counter =", 'var loud = css.Class("loud", "letter-spacing: 5px")\n\nvar counter ='], [islands, "Class(counter)", "Class(counter, loud)"])
    await until("a new class works", () => win().getComputedStyle($("header button")).letterSpacing === "5px")
    check("the island still keeps its state", text("header button") === likes)
    await edit([islands, "letter-spacing: 5px", "letter-spacing: 6px"])
    await until("and changes", () => win().getComputedStyle($("header button")).letterSpacing === "6px")
    check("typed text stays", $("input[name=text]").value === "typed")
    check("without loading the page", sameDocument())
  },

  // The same with the command kwy dev, whose server is another program.
  async devStyles() {
    const app = "examples/shop/app/app.go"
    const islands = "examples/shop/islands/islands.go"
    await tests.hotStyles()
    const run = async () => (await fetch("/")).headers.get("server-timing").match(/"(.*?)~/)[1]
    const width = () => win().getComputedStyle(doc().body).maxWidth
    // The server has all of that soon.
    await until("the server follows", () => win().fetch("/").then((r) => r.text()).then((t) => { win().found = t.includes("counter loud") }) && win().found)
    await pause(500)
    const before = await run()
    win().mark = $("h1").firstChild
    await edit([app, "max-width: 40rem", "max-width: 41rem"])
    await until("rules without a class change", () => width() === "656px")
    await edit([app, "max-width: 41rem", "max-width: 42rem"])
    await until("again", () => width() === "672px")
    await edit([app, "border-left: 3px", "border-left: 7px"])
    await until("disclosure is interactive", () => { if (!$(".about")) button("About").click(); return $(".about") })
    await until("another sheet changes", () => win().getComputedStyle($(".about")).borderLeftWidth === "7px")
    await pause(500)
    check("the server is still the same", (await run()) === before)
    check("the page's HTML too", $("h1").firstChild === win().mark)

    await edit([app, `css.Class("tall", "height: 150vh")`, `css.Class("tall", "height: "+size)\n\nconst size = "160vh"`])
    await until("a constant needs the server", () => win().fetch("/_app/@css/styles-dev.css").then((r) => r.text()).then((t) => { win().found = t.includes("height: 160vh") }) && win().found)
    check("which has the other changes", width() === "672px")
    await edit([app, `Class("tall",`, `Class("high",`])
    await until("a class can get another name", () => win().fetch("/_app/@css/styles-dev.css").then((r) => r.text()).then((t) => { win().found = t.includes(".high {") && !t.includes(".tall") }) && win().found)
    check("without loading the page", sameDocument())
    await until("each sheet is there once", () => all("link[data-sheet]").length === 2)

    // A new sheet, for an island that is there.
    const kept = text("header button")
    await edit([islands, "var counter =", 'var extra = css.New("extra").Class("extra", "word-spacing: 9px")\n\nvar counter ='], [islands, "Class(counter, loud)", "Class(counter, loud, extra)"])
    await until("a new sheet works", () => win().getComputedStyle($("header button")).wordSpacing === "9px")
    await edit([islands, "word-spacing: 9px", "word-spacing: 8px"])
    await until("and changes", () => win().getComputedStyle($("header button")).wordSpacing === "8px")
    await until("each sheet is still there once", () => all("link[data-sheet]").length === 3)
    check("the island still keeps its state", text("header button") === kept)
    check("still without loading the page", sameDocument())
  },

  // The file with the fallback does not load.
  async missing() {
    await open("/albums/blue/")
    await until("island works", () => { button("Likes").click(); return text("header button") !== "Likes: 1" })
    await until("the problem is logged", () => errors.length > 0)
    errors.length = 0
    all("nav a")[0].click()
    await until("links load pages fully", () => text("h1") === "Albums" && path() === "/" && !sameDocument())
    await until("islands work there too", () => { button("Likes").click(); return text("header button") !== "Likes: 1" })
  },
}
