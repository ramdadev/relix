import { t } from "@/i18n"

const RATE = 48_000
/** One Opus packet is 20 ms, the only length used here. */
const PACKET = RATE / 50
const PACKETS_PER_PAGE = 50

/**
 * Turns an audio file into what WhatsApp plays as a voice message: Opus in an OGG file. Files
 * that already are pass through.
 */
export async function toVoice(file: File): Promise<File> {
  const head = new TextDecoder("latin1").decode(
    await file.slice(0, 128).arrayBuffer()
  )
  if (head.startsWith("OggS") && head.includes("OpusHead")) return file
  if (!("AudioEncoder" in window)) {
    throw new Error(
      t(
        "This browser can't convert audio here. Open Relix over HTTPS, or upload an OGG file with Opus audio."
      )
    )
  }
  const samples = await decode(file)
  const { header, packets } = await encode(samples)
  const bytes = ogg(header, packets, samples.length)
  return new File([bytes], "voice.ogg", { type: "audio/ogg; codecs=opus" })
}

/** Reads any audio the browser can play as one channel at 48 kHz. */
async function decode(file: File) {
  let audio: AudioBuffer
  try {
    audio = await new OfflineAudioContext(1, 1, RATE).decodeAudioData(
      await file.arrayBuffer()
    )
  } catch {
    throw new Error(t("This browser can't read that audio file."))
  }
  const mix = new OfflineAudioContext(1, audio.length, RATE)
  const source = new AudioBufferSourceNode(mix, { buffer: audio })
  source.connect(mix.destination)
  source.start()
  return (await mix.startRendering()).getChannelData(0)
}

async function encode(samples: Float32Array<ArrayBuffer>) {
  const packets: Uint8Array[] = []
  let header: Uint8Array | undefined
  let failure: DOMException | undefined
  const encoder = new AudioEncoder({
    output: (chunk, metadata) => {
      const packet = new Uint8Array(chunk.byteLength)
      chunk.copyTo(packet)
      packets.push(packet)
      const description = metadata?.decoderConfig?.description
      if (description) header ??= toBytes(description)
    },
    error: (error) => (failure = error),
  })
  encoder.configure({
    codec: "opus",
    sampleRate: RATE,
    numberOfChannels: 1,
    bitrate: 32_000,
  })
  // Whole packets, so that the last bit of sound isn't dropped.
  for (let start = 0; start < samples.length; start += PACKET) {
    const data = new Float32Array(PACKET)
    data.set(samples.subarray(start, start + PACKET))
    const frame = new AudioData({
      format: "f32",
      sampleRate: RATE,
      numberOfFrames: PACKET,
      numberOfChannels: 1,
      timestamp: (start / RATE) * 1e6,
      data,
    })
    encoder.encode(frame)
    frame.close()
  }
  try {
    await encoder.flush()
    encoder.close()
  } catch (error) {
    throw failure ?? error
  }
  return { header: header ?? opusHead(), packets }
}

const toBytes = (source: AllowSharedBufferSource) =>
  ArrayBuffer.isView(source)
    ? new Uint8Array(
        source.buffer,
        source.byteOffset,
        source.byteLength
      ).slice()
    : new Uint8Array(source).slice()

const ascii = (text: string) => new TextEncoder().encode(text)

/** The start of an Opus stream with one channel, for browsers that don't give one. */
function opusHead() {
  const head = new Uint8Array(19)
  const view = new DataView(head.buffer)
  head.set(ascii("OpusHead"))
  view.setUint8(8, 1) // version
  view.setUint8(9, 1) // channels
  view.setUint16(10, 312, true) // samples to skip at the start
  view.setUint32(12, RATE, true)
  return head
}

function opusTags() {
  const vendor = ascii("Relix")
  const tags = new Uint8Array(8 + 4 + vendor.length + 4)
  tags.set(ascii("OpusTags"))
  new DataView(tags.buffer).setUint32(8, vendor.length, true)
  tags.set(vendor, 12)
  return tags
}

/** Puts Opus packets in an OGG file (RFC 3533 and RFC 7845). */
function ogg(header: Uint8Array, packets: Uint8Array[], samples: number) {
  const skip = new DataView(header.buffer, header.byteOffset).getUint16(
    10,
    true
  )
  const pages = [page([header], 0, 0, 2), page([opusTags()], 0, 1, 0)]
  for (let start = 0; start < packets.length; start += PACKETS_PER_PAGE) {
    const end = Math.min(start + PACKETS_PER_PAGE, packets.length)
    const isLast = end === packets.length
    pages.push(
      page(
        packets.slice(start, end),
        isLast ? Math.min(skip + samples, end * PACKET) : end * PACKET,
        pages.length,
        isLast ? 4 : 0
      )
    )
  }
  const file = new Uint8Array(
    pages.reduce((sum, { length }) => sum + length, 0)
  )
  let offset = 0
  for (const bytes of pages) {
    file.set(bytes, offset)
    offset += bytes.length
  }
  return file
}

function page(
  packets: Uint8Array[],
  position: number,
  sequence: number,
  flags: number
) {
  // Sizes are written as as many 255s as fit, and then the rest.
  const sizes = packets.flatMap(({ length }) => [
    ...Array<number>(Math.floor(length / 255)).fill(255),
    length % 255,
  ])
  const body = packets.reduce((sum, { length }) => sum + length, 0)
  const bytes = new Uint8Array(27 + sizes.length + body)
  const view = new DataView(bytes.buffer)
  bytes.set(ascii("OggS"))
  view.setUint8(5, flags)
  view.setBigUint64(6, BigInt(position), true)
  view.setUint32(14, 1, true) // stream number
  view.setUint32(18, sequence, true)
  view.setUint8(26, sizes.length)
  bytes.set(sizes, 27)
  let offset = 27 + sizes.length
  for (const packet of packets) {
    bytes.set(packet, offset)
    offset += packet.length
  }
  view.setUint32(22, checksum(bytes), true)
  return bytes
}

function checksum(bytes: Uint8Array) {
  let crc = 0
  for (const byte of bytes) {
    crc ^= byte << 24
    for (let bit = 0; bit < 8; bit++) {
      crc = crc & 0x80000000 ? (crc << 1) ^ 0x04c11db7 : crc << 1
    }
  }
  return crc >>> 0
}
