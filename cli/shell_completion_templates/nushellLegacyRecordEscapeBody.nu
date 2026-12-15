    let hex = ($value | encode hex)
    mut out = ""
    let length = ($hex | str length)
    if $length == 0 { return $out }
    for offset in (0..2..($length - 2)) {
        let pair = ($hex | str substring $offset..($offset + 1))
        let byte = ($pair | into int --radix 16)
        $out = ($out + (match $byte {
            0x5c => "\\\\"
            0x09 => "\\t"
            0x0a => "\\n"
            0x0d => "\\r"
            _ if $byte >= 0x20 and $byte <= 0x7e => ($pair | decode hex | decode utf-8)
            _ => ("\\x" + $pair)
        }))
    }
    $out