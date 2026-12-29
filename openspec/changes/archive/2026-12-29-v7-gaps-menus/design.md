# Design

## Context

- Menus are declared as data by boardwalk and each provider, merged by name, and built once. Whether an item is enabled is worked out each time its menu opens.
- A form is the only way for a service in a menu to get an argument.
- "About" is a system dialog, which cannot have links. It reads the key-values `app.update-available` and `app.update-url`.
- The catalogue locations come from the settings, are loaded before the menus are built, and do not change while strongbox runs.
- GitHub's `/rate_limit` can be asked without using up the limit.

## Goals / Non-Goals

**Goals:**

- One way to declare a menu item, whatever it does.

**Non-Goals:**

- Menus that change while the application runs, other than ticks and disabled items.
- Submenus other than "Columns".

## Decisions

### A menu item

```
MenuItem {
    Name      string
    Fn        func(*App)
    ServiceID string
    ArgList   []KeyVal          // given to the service, so no form is needed for them
    Key       string            // "Ctrl+Q", "F5"
    Ticked    func(*App) bool   // nil is an item without a tick
}
```

Menus stay static: declared as data and built once the providers have started. Only ticks and disabled items are worked out as a menu opens, as disabled items are now. What cannot be used is greyed out, never hidden, and so is a menu with nothing in it, such as "Edit". The strongbox provider lists the catalogues when it declares its menus.

A service that needs more than `ArgList` still opens a form, with those filled in.

### Shortcuts

`Key` is text, as it is shown, and is turned into Tk's name for it. Keys are bound when the menus are built. A key that is not understood, or is already used, is logged as a WARN and left out. Pressing one does what choosing its item does, and nothing when the item is disabled.

Esc is not a menu item's. It closes the side panel of the current tab, whether that is Properties or a form.

There are few on purpose. Alt reaches everything in the menus.

### Alt

Each menu underlines the first of its letters that no menu before it has: File, Edit, View, Provider Services, Catalogue, Cache with "a", and so on. Tk opens it with Alt. Nothing is declared.

### About

A small window of our own, with a line of text for each line of the message. A line that is a link, by the same rule Properties uses, is shown as one and is clicked to open it. Esc and a button close it.

### Status text

`Provider.Status(*App) StatusText`, a text and the ID of the service that clicking it calls, is asked when no job is running and the state has changed, at most once for all the changes waiting. The texts of several providers are joined. With none, the status bar says "idle", as now. Counting 12,278 catalogue addons takes 0.24 ms.

A newer version is a second text on the right, from the key-values "About" uses.

### Statistics

Statistics are an item of their own, `Stats`, in state under a fixed ID. The service that shows them works them out, asks GitHub for the request limit, puts them in state and opens Properties for them. Properties shows any item, so no new panel is needed. No tab lists it.

They are as they were when opened. Opening them again updates them. GitHub is asked each time, as asking does not count towards the limit. Its answer is not stored: the request has the header `Cache-Control: no-store`, which the HTTP cache now honours. A failure leaves its part out.

### Preferences

Strongbox 7 had three ticks. "Remove addon zip after installation" set the number of zips to keep to none or all. Strongbox 8 can keep any number, so that one stays a form, on its own.

### Provider Services

Choosing any item of "Provider Services" stopped the whole application: its form waits for the GUI's thread, and was opened from it. It is now opened from another.

## Risks / Trade-offs

- **Users of strongbox 7 lose seven shortcuts.** One is a line to bring back.
- **The status text asks each provider often.** A slow one would hold up the GUI. The interface says so.
- **A new method on `Provider`**, the second in this work. All providers are in this repository.
