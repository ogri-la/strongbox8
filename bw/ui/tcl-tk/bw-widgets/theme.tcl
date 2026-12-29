# the colours of the theme in use, given by the application, and what uses them that Tk's own themes do
# not reach: tables, menus and plain windows. no colour is written here.

namespace eval ::bw::theme {
    variable colour ;# name => value, see `theme.go`
    array set colour {}
}

# has the lines of a table styled each time tablelist makes them.
proc ::bw::theme::follow_lines {} {
    if {[info procs ::tablelist::createSeps] eq ""} {
        auto_load ::tablelist::createSeps
    }
    trace add execution ::tablelist::createSeps leave ::bw::theme::lines_made
}

# called with the call that made the lines, "tablelist::createSeps .table".
proc ::bw::theme::lines_made {call args} {
    style_lines [lindex $call 1]
}

# uses the Tk theme `tk_theme` and the colours in `colour_list`, a list of names and values, for
# everything there is and everything made from now on.
proc ::bw::theme::use {tk_theme colour_list} {
    variable colour
    array set colour $colour_list
    if {$tk_theme ni [ttk::style theme names]} {
        if {$tk_theme eq "bw_dark"} {
            define_dark
        } else {
            package require ttk::theme::$tk_theme
            ttk::style theme use $tk_theme
            ttk::theme::${tk_theme}::apply_overrides
        }
    }
    ttk::style theme use $tk_theme
    foreach option {background foreground activeBackground activeForeground disabledForeground selectColor} {
        option add *Menu.$option [dict get [menu_options] -[string tolower $option]] userDefault
    }
    foreach {option value} {borderWidth 1 relief raised font {TkDefaultFont 11} activeBorderWidth 4} {
        option add *Menu.$option $value userDefault
    }
    # these are made with a colour of their own, and tables and tabs are made later
    option add *Toplevel.background $colour(window) userDefault
    option add *Panedwindow.background $colour(divider) userDefault
    style_all .
}

# colours the widget `w` and all of those in it.
proc ::bw::theme::style_all {w} {
    variable colour
    switch -- [winfo class $w] {
        Tablelist {
            style_table $w
            return
        }
        Menu {
            $w configure {*}[menu_options]
        }
        Tk - Toplevel - Frame {
            catch {$w configure -background $colour(window)} ;# one of Tk's own frames has no such option
        }
        Panedwindow {
            $w configure -background $colour(divider)
        }
    }
    foreach child [winfo children $w] {
        style_all $child
    }
}

# returns the options of a menu that have a colour, and their values.
proc ::bw::theme::menu_options {} {
    variable colour
    return [list -background $colour(menu) -foreground $colour(menu-text) \
        -activebackground $colour(menu-active) -activeforeground $colour(menu-active-text) \
        -disabledforeground $colour(menu-disabled) -selectcolor $colour(menu-text)]
}

# styles the table `w`. the option database is not reliable for one, so it is configured.
proc ::bw::theme::style_table {w} {
    variable colour
    $w configure \
        -background $colour(table) \
        -foreground $colour(table-text) \
        -stripebackground $colour(table-stripe) \
        -selectbackground $colour(table-select) \
        -selectforeground $colour(table-text) \
        -labelbackground $colour(table-heading) \
        -labelforeground $colour(table-text) \
        -labelfont {TkDefaultFont 11 bold} \
        -labelheight 1 \
        -labelpady 5 \
        -labelborderwidth 1 \
        -font {TkDefaultFont 11} \
        -spacing 5 \
        -borderwidth 0 \
        -showseparators 1 \
        -showhorizseparator 0 \
        -fullseparators 1
    $w configure \
        -highlightbackground $colour(divider) \
        -highlightcolor $colour(table-focus)
    style_lines $w
}

# returns `true` when the theme in use has no shading.
proc ::bw::theme::is_flat {} {
    return [expr {[ttk::style theme use] eq "bw_dark"}]
}

# styles the headings of the table `w` and the lines between its columns, which are plain frames. both are
# made again as the columns change, with the relief Tk gives them, see `follow_lines`. they are flat in the
# dark theme, where Tk's shading is too bright.
proc ::bw::theme::style_lines {w} {
    variable colour
    set relief [expr {[is_flat] ? "flat" : "raised"}]
    $w configure -labelrelief $relief
    foreach label [$w labels] {
        $label configure -relief $relief
    }
    foreach line [winfo children $w] {
        if {![string match "*sep*" [winfo name $line]] || [winfo class $line] ne "Frame"} {
            continue
        }
        if {[is_flat]} {
            $line configure -background $colour(table-line) -relief flat -borderwidth 0
        } else {
            $line configure -background $colour(table-line) -relief sunken -borderwidth 1
        }
    }
}

# makes the dark Tk theme. it is drawn from colours by Tk's `clam`, with the sizes of `parade`.
proc ::bw::theme::define_dark {} {
    variable colour
    ttk::style theme create bw_dark -parent clam -settings {
        ttk::style configure . \
            -background $colour(window) \
            -foreground $colour(text) \
            -bordercolor $colour(border) \
            -darkcolor $colour(raised) \
            -lightcolor $colour(raised) \
            -troughcolor $colour(field) \
            -focuscolor $colour(focus) \
            -selectbackground $colour(select) \
            -selectforeground $colour(select-text) \
            -insertcolor $colour(text) \
            -arrowcolor $colour(text) \
            -font TkDefaultFont
        ttk::style map . \
            -background [list disabled $colour(window) active $colour(hover)] \
            -foreground [list disabled $colour(disabled)] \
            -arrowcolor [list disabled $colour(disabled)]

        foreach style {TButton TMenubutton} {
            ttk::style configure $style -background $colour(raised) -bordercolor $colour(border) -relief raised
        }
        ttk::style configure TButton -padding {10 5 10 5} -anchor center
        ttk::style configure TMenubutton -padding {8 5 8 5}

        foreach style {TCheckbutton TRadiobutton} {
            ttk::style configure $style -padding 1 -indicatormargin {1 1 6 1} -indicatorsize 12 \
                -indicatorbackground $colour(field) -indicatorforeground $colour(text)
            ttk::style map $style \
                -background [list active $colour(window)] \
                -indicatorbackground [list selected $colour(select)]
        }

        ttk::style configure TEntry -padding {5 5 1 5} -insertwidth 1 -fieldbackground $colour(field)
        ttk::style configure TCombobox -padding {5 5 1 5} -fieldbackground $colour(field) -background $colour(raised)
        foreach style {TEntry TCombobox} {
            ttk::style map $style \
                -fieldbackground [list readonly $colour(window) disabled $colour(window)] \
                -bordercolor [list focus $colour(focus)] \
                -lightcolor [list focus $colour(focus)]
        }

        ttk::style configure TNotebook -tabmargins {10 10 0 0}
        ttk::style configure TNotebook.Tab -padding {15 5 15 5} -font {TkDefaultFont 12} -background $colour(window)
        ttk::style map TNotebook.Tab -background [list selected $colour(raised) active $colour(hover)]

        ttk::style configure TScrollbar -background $colour(raised)
        ttk::style configure TProgressbar -background $colour(progress) -lightcolor $colour(progress) -darkcolor $colour(progress)
        ttk::style configure TLabel -padding {5 10 5 10}
        ttk::style configure Sash -sashthickness 6 -gripcount 16
        ttk::style configure TLabelframe -borderwidth 2 -relief raised
    }
}

::bw::theme::follow_lines
