    let bytes = ($value | encode utf-8)
    mut out = ""
    let length = ($bytes | bytes length)
    if $length == 0 { return $out }
    let hex = "000102030405060708090A0B0C0D0E0F101112131415161718191A1B1C1D1E1F202122232425262728292A2B2C2D2E2F303132333435363738393A3B3C3D3E3F404142434445464748494A4B4C4D4E4F505152535455565758595A5B5C5D5E5F606162636465666768696A6B6C6D6E6F707172737475767778797A7B7C7D7E7F808182838485868788898A8B8C8D8E8F909192939495969798999A9B9C9D9E9FA0A1A2A3A4A5A6A7A8A9AAABACADAEAFB0B1B2B3B4B5B6B7B8B9BABBBCBDBEBFC0C1C2C3C4C5C6C7C8C9CACBCCCDCECFD0D1D2D3D4D5D6D7D8D9DADBDCDDDEDFE0E1E2E3E4E5E6E7E8E9EAEBECEDEEEFF0F1F2F3F4F5F6F7F8F9FAFBFCFDFEFF"
    for offset in 0..($length - 1) {
        let one = ($bytes | bytes at [$offset ($offset + 1)])
        let byte = ($one | into int)
        let escaped = (if $byte == 0x5c {
            "\\\\"
        } else if $byte == 0x09 {
            "\\t"
        } else if $byte == 0x0a {
            "\\n"
        } else if $byte == 0x0d {
            "\\r"
        } else if $byte >= 0x20 and $byte <= 0x7e {
            $one | decode utf-8
        } else {
            let pair_start = ($byte * 2)
            let pair = ($hex | str substring $pair_start..($pair_start + 2))
            "\\x" + $pair
        })
        $out = ($out + $escaped)
    }
    $out