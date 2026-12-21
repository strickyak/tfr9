if {$argc > 0} {
  eval [concat [list on tfr911h run turbolab] $argv]
} else {
  on tfr911h run turbolab
}
bye
