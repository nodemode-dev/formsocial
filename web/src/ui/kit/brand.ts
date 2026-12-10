const MARK = '/brand/formsocial-icon.png';

export function brandMark(size: number, label = 'FormSocial'): string {
  return `<img class="fs-mark" src="${MARK}" width="${size}" height="${size}" alt="${label}" decoding="async" draggable="false">`;
}
