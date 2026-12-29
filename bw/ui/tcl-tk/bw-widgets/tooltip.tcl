# a small window of text beside the pointer. there is one, whatever it is about.

namespace eval ::bw::tooltip {
    variable delay 400 ;# milliseconds the pointer rests before the text is shown
    variable pending ""
    variable win .bw_tooltip
}

# shows `text` once the pointer has rested, in place of any shown or waiting now.
proc ::bw::tooltip::later {text} {
    variable delay
    variable pending
    cancel
    set pending [after $delay [list ::bw::tooltip::show $text]]
}

# hides the text and forgets any that is waiting. takes and ignores the table asking.
proc ::bw::tooltip::cancel {args} {
    variable pending
    variable win
    after cancel $pending
    set pending ""
    destroy $win
}

proc ::bw::tooltip::show {text} {
    variable win
    cancel
    set x [winfo pointerx .]
    set y [winfo pointery .]
    if {$x < 0} {
        return ;# the pointer is on another screen
    }
    toplevel $win -background $::bw::theme::colour(tooltip-border)
    wm withdraw $win
    wm overrideredirect $win 1
    pack [label $win.text -text $text -justify left -wraplength 500 \
        -background $::bw::theme::colour(tooltip) -foreground $::bw::theme::colour(tooltip-text) -padx 6 -pady 3] -padx 1 -pady 1
    update idletasks
    lassign [place_at $x $y [winfo reqwidth $win] [winfo reqheight $win] \
        [winfo screenwidth $win] [winfo screenheight $win]] left top
    wm geometry $win +$left+$top
    wm deiconify $win
    raise $win
}

# returns the left and top of a window of `width` by `height` near the pointer at `x`, `y`: below
# and to the right, but above it or further left where it would leave the screen. it is never under
# the pointer, which would then leave the table and hide it.
proc ::bw::tooltip::place_at {x y width height screen_width screen_height} {
    set left [expr {max(0, min($x + 12, $screen_width - $width))}]
    set top [expr {$y + 18}]
    if {$top + $height > $screen_height} {
        set top [expr {max(0, $y - $height - 6)}]
    }
    return [list $left $top]
}
