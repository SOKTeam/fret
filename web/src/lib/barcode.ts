// Code 128 encoding (set B) for the "Libre Barcode 128" font: start character, data,
// checksum, stop character. Values 0–94 map to ASCII characters 32–126,
// values 95–106 to characters 195–206 (font convention).

const START_B = 104;
const STOP = 106;

function glyph(value: number): string {
	return String.fromCharCode(value < 95 ? value + 32 : value + 100);
}

/** Returns the text to display with the Libre Barcode 128 font to encode data (printable ASCII). */
export function code128(data: string): string {
	const values = [...data].map((c) => c.charCodeAt(0) - 32).filter((v) => v >= 0 && v < 95);
	let sum = START_B;
	values.forEach((v, i) => (sum += v * (i + 1)));
	return glyph(START_B) + values.map(glyph).join('') + glyph(sum % 103) + glyph(STOP);
}
