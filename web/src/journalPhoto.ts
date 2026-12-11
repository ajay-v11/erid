export const journalPhotoTypes = 'image/jpeg,image/png,image/webp';

const maxSide = 2560;
const jpegSizeLimit = 2 * 1024 * 1024;

async function readHeader(file: Blob, offset: number, length: number) {
  return new DataView(await file.slice(offset, offset + length).arrayBuffer());
}

function exifSwapsAxes(data: DataView) {
  // JPEG carries an Exif\0\0 prefix; PNG and WebP may carry bare TIFF.
  const tiff = data.byteLength >= 6 && data.getUint32(0) === 0x45786966 && data.getUint16(4) === 0 ? 6 : 0;
  if (data.byteLength < tiff + 8) return false;
  const endian = data.getUint16(tiff);
  const little = endian === 0x4949;
  if ((!little && endian !== 0x4d4d) || data.getUint16(tiff + 2, little) !== 42) return false;
  const directory = tiff + data.getUint32(tiff + 4, little);
  if (directory + 2 > data.byteLength) return false;
  const count = data.getUint16(directory, little);
  for (let i = 0; i < count; i++) {
    const field = directory + 2 + i * 12;
    if (field + 12 > data.byteLength) break;
    if (data.getUint16(field, little) === 0x0112 && data.getUint16(field + 2, little) === 3) {
      const orientation = data.getUint16(field + 8, little);
      return orientation >= 5 && orientation <= 8;
    }
  }
  return false;
}

type PhotoSize = { width: number; height: number };

async function jpegSize(file: Blob): Promise<PhotoSize | undefined> {
  let size: PhotoSize | undefined;
  let swap = false;
  // JPEG stores dimensions in a start-of-frame segment, after any metadata.
  for (let offset = 2; offset + 4 <= file.size;) {
    const segment = await readHeader(file, offset, 9);
    if (segment.getUint8(0) !== 0xff) break;
    const marker = segment.getUint8(1);
    if (marker === 0xff) { offset++; continue; } // Marker padding.
    if (marker === 0xda || marker === 0xd9) break; // Start of scan or end of image.
    const length = segment.getUint16(2);
    if (length < 2 || offset + 2 + length > file.size) break;
    const isFrame = marker >= 0xc0 && marker <= 0xcf && ![0xc4, 0xc8, 0xcc].includes(marker);
    if (isFrame && length >= 8) {
      size = { width: segment.getUint16(7), height: segment.getUint16(5) };
    } else if (marker === 0xe1 && length >= 16 && segment.getUint32(4) === 0x45786966) {
      swap = exifSwapsAxes(await readHeader(file, offset + 4, length - 2));
    }
    offset += 2 + length;
  }
  return size && orientSize(size, swap);
}

function orientSize({ width, height }: PhotoSize, swap: boolean): PhotoSize {
  return swap ? { width: height, height: width } : { width, height };
}

async function chunkedExifSwapsAxes(file: Blob, offset: number, webp: boolean) {
  const exif = webp ? 0x45584946 : 0x65584966; // EXIF / eXIf
  while (offset + 8 <= file.size) {
    const chunk = await readHeader(file, offset, 8);
    const type = chunk.getUint32(webp ? 0 : 4);
    const length = chunk.getUint32(webp ? 4 : 0, webp);
    if (type === exif && length <= 65535) {
      return exifSwapsAxes(await readHeader(file, offset + 8, length));
    }
    offset += 8 + length + (webp ? length % 2 : 4); // RIFF padding or PNG CRC.
  }
  return false;
}

function webpSize(header: DataView): PhotoSize | undefined {
  const chunk = header.getUint32(12);
  if (chunk === 0x56503858) { // VP8X, extended WebP
    return { width: (header.getUint32(24, true) & 0xffffff) + 1, height: (header.getUint32(26, true) >>> 8) + 1 };
  }
  if (chunk === 0x5650384c) { // VP8L, lossless WebP
    const bits = header.getUint32(21, true);
    return { width: (bits & 0x3fff) + 1, height: ((bits >>> 14) & 0x3fff) + 1 };
  }
  if (chunk === 0x56503820) { // VP8, lossy WebP
    return { width: header.getUint16(26, true) & 0x3fff, height: header.getUint16(28, true) & 0x3fff };
  }
}

// Read only headers, skipping compressed pixel data without allocating a bitmap.
async function photoHeader(file: File) {
  const header = await readHeader(file, 0, 30);
  if (header.byteLength >= 2 && header.getUint16(0) === 0xffd8) {
    return { size: await jpegSize(file), jpeg: true };
  }
  if (header.byteLength >= 24 && header.getUint32(0) === 0x89504e47 && header.getUint32(12) === 0x49484452) {
    const size = { width: header.getUint32(16), height: header.getUint32(20) };
    return { size: orientSize(size, await chunkedExifSwapsAxes(file, 33, false)), jpeg: false };
  }
  if (header.byteLength >= 30 && header.getUint32(0) === 0x52494646 && header.getUint32(8) === 0x57454250) {
    const size = webpSize(header);
    const hasExif = header.getUint32(12) === 0x56503858 && (header.getUint8(20) & 0x08) !== 0;
    return { size: size && orientSize(size, hasExif && await chunkedExifSwapsAxes(file, 12, true)), jpeg: false };
  }
}

/** Browser adapter for camera/library files; shared journal logic receives a Blob. */
export async function prepareJournalPhoto(file: File) {
  if (file.type && !journalPhotoTypes.split(',').includes(file.type)) {
    throw new Error('Choose a JPEG, PNG or WebP photo.');
  }
  const photo = await photoHeader(file);
  if (!photo?.size?.width || !photo.size.height) throw new Error("Couldn't read the photo dimensions.");
  const { width, height } = photo.size;
  const longSide = Math.max(width, height);
  if (photo.jpeg && file.size <= jpegSizeLimit && longSide <= maxSide) return file;

  const scale = Math.min(1, maxSide / longSide);
  const bitmap = await createImageBitmap(file, {
    resizeWidth: Math.max(1, Math.round(width * scale)),
    resizeHeight: Math.max(1, Math.round(height * scale)),
    resizeQuality: 'high',
    imageOrientation: 'from-image',
  });
  try {
    const canvas = document.createElement('canvas');
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    const context = canvas.getContext('2d');
    if (!context) throw new Error("Couldn't resize the photo.");
    context.fillStyle = '#fff';
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(bitmap, 0, 0);
    const jpeg = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.85));
    if (!jpeg) throw new Error("Couldn't resize the photo.");
    return new File([jpeg], 'moment.jpg', { type: 'image/jpeg' });
  } finally {
    bitmap.close();
  }
}
