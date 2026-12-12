#!/usr/bin/env python3

import struct
import sys

ISA_NEEDED = 0xC0008002
V2_MASK = 0b0011  # baseline | v2


def patch(path: str) -> None:
    with open(path, "rb") as fh:
        data = bytearray(fh.read())

    note = section_file_range(data, ".note.gnu.property")
    if note is None:
        return
    start, end = note
    blob = data[start:end]
    if len(blob) < 12:
        return

    namesz, descsz, note_type = struct.unpack_from("<III", blob, 0)
    if note_type != 5:
        return
    name_end = 12 + align4(namesz)
    desc_end = name_end + descsz
    if desc_end > len(blob):
        return

    offset = name_end
    changed = False
    while offset + 8 <= desc_end:
        prop_type, prop_size = struct.unpack_from("<II", blob, offset)
        data_at = offset + 8
        next_at = data_at + align8(prop_size)
        if next_at > desc_end:
            break
        if prop_type == ISA_NEEDED and prop_size >= 4:
            level = struct.unpack_from("<I", blob, data_at)[0]
            capped = level & V2_MASK
            if capped != level:
                struct.pack_into("<I", blob, data_at, capped)
                changed = True
        offset = next_at

    if not changed:
        return
    data[start:end] = blob
    with open(path, "wb") as fh:
        fh.write(data)


def align4(size: int) -> int:
    return (size + 3) & ~3


def align8(size: int) -> int:
    return (size + 7) & ~7


def section_file_range(elf: bytearray, name: str):
    if elf[:4] != b"\x7fELF" or elf[4] != 2 or elf[5] != 1:
        return None
    e_shoff = struct.unpack_from("<Q", elf, 40)[0]
    e_shentsize = struct.unpack_from("<H", elf, 58)[0]
    e_shnum = struct.unpack_from("<H", elf, 60)[0]
    e_shstrndx = struct.unpack_from("<H", elf, 62)[0]
    if e_shoff == 0 or e_shnum == 0 or e_shstrndx >= e_shnum:
        return None

    def shdr(index: int) -> tuple:
        at = e_shoff + index * e_shentsize
        return struct.unpack_from("<IIQQQQIIQQ", elf, at)

    str_off = shdr(e_shstrndx)[4]
    for index in range(e_shnum):
        name_off, _, _, _, file_off, size = shdr(index)[:6]
        end = str_off + name_off
        label = elf[end : elf.find(b"\x00", end)].decode()
        if label == name:
            return file_off, file_off + size
    return None


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: patch_isa.py BINARY")
    patch(sys.argv[1])
