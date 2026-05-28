// Polyfill for Array.prototype.toReversed which is missing in Node.js < v20
if (!Array.prototype.toReversed) {
  Array.prototype.toReversed = function() {
    return [...this].reverse();
  };
}
