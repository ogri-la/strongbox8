# progress bars in the cells of a table.

namespace eval ::bw::progress {}

# makes the progress bar `win` for a cell of the table `tbl`, a cell's `-window` command.
# clicks on it reach the table, as clicks on the cell's text do.
proc ::bw::progress::make {tbl row col win} {
    ttk::progressbar $win -length 90 -maximum 100
    bindtags $win [linsert [bindtags $win] 1 [$tbl bodytag] TablelistBody]
}

# sets the bar in the cell `cell` of the table `tbl` to `percent`. a negative one is a bar that
# moves without filling, for work of unknown size.
proc ::bw::progress::set_percent {tbl cell percent} {
    set win [$tbl windowpath $cell]
    if {$win eq ""} {
        return
    }
    if {$percent < 0} {
        if {[$win cget -mode] ne "indeterminate"} {
            $win configure -mode indeterminate
            $win start 40
        }
        return
    }
    if {[$win cget -mode] eq "indeterminate"} {
        $win stop
        $win configure -mode determinate
    }
    $win configure -value $percent
}
