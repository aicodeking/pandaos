#!/usr/bin/env node
import { createRequire as __pandaosCreateRequire } from "node:module";
const require = __pandaosCreateRequire(import.meta.url);
var __create = Object.create;
var __defProp = Object.defineProperty;
var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
var __getOwnPropNames = Object.getOwnPropertyNames;
var __getProtoOf = Object.getPrototypeOf;
var __hasOwnProp = Object.prototype.hasOwnProperty;
var __require = /* @__PURE__ */ ((x) => typeof require !== "undefined" ? require : typeof Proxy !== "undefined" ? new Proxy(x, {
  get: (a, b) => (typeof require !== "undefined" ? require : a)[b]
}) : x)(function(x) {
  if (typeof require !== "undefined") return require.apply(this, arguments);
  throw Error('Dynamic require of "' + x + '" is not supported');
});
var __commonJS = (cb, mod) => function __require2() {
  try {
    return mod || (0, cb[__getOwnPropNames(cb)[0]])((mod = { exports: {} }).exports, mod), mod.exports;
  } catch (e) {
    throw mod = 0, e;
  }
};
var __copyProps = (to, from, except, desc) => {
  if (from && typeof from === "object" || typeof from === "function") {
    for (let key of __getOwnPropNames(from))
      if (!__hasOwnProp.call(to, key) && key !== except)
        __defProp(to, key, { get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
  }
  return to;
};
var __toESM = (mod, isNodeMode, target) => (target = mod != null ? __create(__getProtoOf(mod)) : {}, __copyProps(
  // If the importer is in node compatibility mode or this is not an ESM
  // file that has been converted to a CommonJS file using a Babel-
  // compatible transform (i.e. "__esModule" has not been set), then set
  // "default" to the CommonJS "module.exports" for node compatibility.
  isNodeMode || !mod || !mod.__esModule ? __defProp(target, "default", { value: mod, enumerable: true }) : target,
  mod
));

// node_modules/ws/lib/constants.js
var require_constants = __commonJS({
  "node_modules/ws/lib/constants.js"(exports, module) {
    "use strict";
    var BINARY_TYPES = ["nodebuffer", "arraybuffer", "fragments"];
    var hasBlob = typeof Blob !== "undefined";
    if (hasBlob) BINARY_TYPES.push("blob");
    module.exports = {
      BINARY_TYPES,
      CLOSE_TIMEOUT: 3e4,
      EMPTY_BUFFER: Buffer.alloc(0),
      GUID: "258EAFA5-E914-47DA-95CA-C5AB0DC85B11",
      hasBlob,
      kForOnEventAttribute: /* @__PURE__ */ Symbol("kIsForOnEventAttribute"),
      kListener: /* @__PURE__ */ Symbol("kListener"),
      kStatusCode: /* @__PURE__ */ Symbol("status-code"),
      kWebSocket: /* @__PURE__ */ Symbol("websocket"),
      NOOP: () => {
      }
    };
  }
});

// node_modules/ws/lib/buffer-util.js
var require_buffer_util = __commonJS({
  "node_modules/ws/lib/buffer-util.js"(exports, module) {
    "use strict";
    var { websocketMask, websocketUnmask } = __require("http");
    var {
      types: { isAnyArrayBuffer }
    } = __require("util");
    var { EMPTY_BUFFER } = require_constants();
    var FastBuffer = Buffer[Symbol.species];
    function concat(list2, totalLength) {
      if (list2.length === 0) return EMPTY_BUFFER;
      if (list2.length === 1) return list2[0];
      const target = Buffer.allocUnsafe(totalLength);
      let offset = 0;
      for (let i = 0; i < list2.length; i++) {
        const buf = list2[i];
        target.set(buf, offset);
        offset += buf.length;
      }
      if (offset < totalLength) {
        return new FastBuffer(target.buffer, target.byteOffset, offset);
      }
      return target;
    }
    function _mask(source, mask, output, offset, length) {
      for (let i = 0; i < length; i++) {
        output[offset + i] = source[i] ^ mask[i & 3];
      }
    }
    function _unmask(buffer, mask) {
      for (let i = 0; i < buffer.length; i++) {
        buffer[i] ^= mask[i & 3];
      }
    }
    function toArrayBuffer(buf) {
      if (buf.length === buf.buffer.byteLength) {
        return buf.buffer;
      }
      return buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.length);
    }
    function toBuffer(data) {
      toBuffer.readOnly = true;
      if (Buffer.isBuffer(data)) return data;
      let buf;
      if (isAnyArrayBuffer(data)) {
        buf = new FastBuffer(data);
      } else if (ArrayBuffer.isView(data)) {
        buf = new FastBuffer(data.buffer, data.byteOffset, data.byteLength);
      } else {
        buf = Buffer.from(data);
        toBuffer.readOnly = false;
      }
      return buf;
    }
    module.exports = {
      concat,
      mask: _mask,
      toArrayBuffer,
      toBuffer,
      unmask: _unmask
    };
    if (websocketMask) {
      module.exports.mask = function(source, mask, output, offset, length) {
        if (length < 24) _mask(source, mask, output, offset, length);
        else websocketMask(source, mask, output, offset, length);
      };
      module.exports.unmask = function(buffer, mask) {
        if (buffer.length < 24) _unmask(buffer, mask);
        else websocketUnmask(buffer, mask);
      };
    } else if (!process.env.WS_NO_BUFFER_UTIL) {
      try {
        const bufferUtil = __require("bufferutil");
        module.exports.mask = function(source, mask, output, offset, length) {
          if (length < 48) _mask(source, mask, output, offset, length);
          else bufferUtil.mask(source, mask, output, offset, length);
        };
        module.exports.unmask = function(buffer, mask) {
          if (buffer.length < 32) _unmask(buffer, mask);
          else bufferUtil.unmask(buffer, mask);
        };
      } catch (e) {
      }
    }
  }
});

// node_modules/ws/lib/limiter.js
var require_limiter = __commonJS({
  "node_modules/ws/lib/limiter.js"(exports, module) {
    "use strict";
    var kDone = /* @__PURE__ */ Symbol("kDone");
    var kRun = /* @__PURE__ */ Symbol("kRun");
    var Limiter = class {
      /**
       * Creates a new `Limiter`.
       *
       * @param {Number} [concurrency=Infinity] The maximum number of jobs allowed
       *     to run concurrently
       */
      constructor(concurrency) {
        this[kDone] = () => {
          this.pending--;
          this[kRun]();
        };
        this.concurrency = concurrency || Infinity;
        this.jobs = [];
        this.pending = 0;
      }
      /**
       * Adds a job to the queue.
       *
       * @param {Function} job The job to run
       * @public
       */
      add(job) {
        this.jobs.push(job);
        this[kRun]();
      }
      /**
       * Removes a job from the queue and runs it if possible.
       *
       * @private
       */
      [kRun]() {
        if (this.pending === this.concurrency) return;
        if (this.jobs.length) {
          const job = this.jobs.shift();
          this.pending++;
          job(this[kDone]);
        }
      }
    };
    module.exports = Limiter;
  }
});

// node_modules/ws/lib/permessage-deflate.js
var require_permessage_deflate = __commonJS({
  "node_modules/ws/lib/permessage-deflate.js"(exports, module) {
    "use strict";
    var zlib = __require("zlib");
    var bufferUtil = require_buffer_util();
    var Limiter = require_limiter();
    var { kStatusCode } = require_constants();
    var FastBuffer = Buffer[Symbol.species];
    var TRAILER = Buffer.from([0, 0, 255, 255]);
    var kPerMessageDeflate = /* @__PURE__ */ Symbol("permessage-deflate");
    var kTotalLength = /* @__PURE__ */ Symbol("total-length");
    var kCallback = /* @__PURE__ */ Symbol("callback");
    var kBuffers = /* @__PURE__ */ Symbol("buffers");
    var kError = /* @__PURE__ */ Symbol("error");
    var windowBitsRegex = /^(?:[89]|1[0-5])$/;
    var zlibLimiter;
    var PerMessageDeflate2 = class {
      /**
       * Creates a PerMessageDeflate instance.
       *
       * @param {Object} [options] Configuration options
       * @param {(Boolean|Number)} [options.clientMaxWindowBits] Advertise support
       *     for, or request, a custom client window size
       * @param {Boolean} [options.clientNoContextTakeover=false] Advertise/
       *     acknowledge disabling of client context takeover
       * @param {Number} [options.concurrencyLimit=10] The number of concurrent
       *     calls to zlib
       * @param {Boolean} [options.isServer=false] Create the instance in either
       *     server or client mode
       * @param {Number} [options.maxPayload=0] The maximum allowed message length
       * @param {(Boolean|Number)} [options.serverMaxWindowBits] Request/confirm the
       *     use of a custom server window size
       * @param {Boolean} [options.serverNoContextTakeover=false] Request/accept
       *     disabling of server context takeover
       * @param {Number} [options.threshold=1024] Size (in bytes) below which
       *     messages should not be compressed if context takeover is disabled
       * @param {Object} [options.zlibDeflateOptions] Options to pass to zlib on
       *     deflate
       * @param {Object} [options.zlibInflateOptions] Options to pass to zlib on
       *     inflate
       */
      constructor(options) {
        this._options = options || {};
        this._threshold = this._options.threshold !== void 0 ? this._options.threshold : 1024;
        this._maxPayload = this._options.maxPayload | 0;
        this._isServer = !!this._options.isServer;
        this._deflate = null;
        this._inflate = null;
        this.params = null;
        if (!zlibLimiter) {
          const concurrency = this._options.concurrencyLimit !== void 0 ? this._options.concurrencyLimit : 10;
          zlibLimiter = new Limiter(concurrency);
        }
      }
      /**
       * @type {String}
       */
      static get extensionName() {
        return "permessage-deflate";
      }
      /**
       * Create an extension negotiation offer.
       *
       * @return {Object} Extension parameters
       * @public
       */
      offer() {
        const params = {};
        if (this._options.serverNoContextTakeover) {
          params.server_no_context_takeover = true;
        }
        if (this._options.clientNoContextTakeover) {
          params.client_no_context_takeover = true;
        }
        if (this._options.serverMaxWindowBits) {
          params.server_max_window_bits = this._options.serverMaxWindowBits;
        }
        if (this._options.clientMaxWindowBits) {
          params.client_max_window_bits = this._options.clientMaxWindowBits;
        } else if (this._options.clientMaxWindowBits == null) {
          params.client_max_window_bits = true;
        }
        return params;
      }
      /**
       * Accept an extension negotiation offer/response.
       *
       * @param {Array} configurations The extension negotiation offers/response
       * @return {Object} Accepted configuration
       * @public
       */
      accept(configurations) {
        configurations = this.normalizeParams(configurations);
        this.params = this._isServer ? this.acceptAsServer(configurations) : this.acceptAsClient(configurations);
        return this.params;
      }
      /**
       * Releases all resources used by the extension.
       *
       * @public
       */
      cleanup() {
        if (this._inflate) {
          this._inflate.close();
          this._inflate = null;
        }
        if (this._deflate) {
          const callback = this._deflate[kCallback];
          this._deflate.close();
          this._deflate = null;
          if (callback) {
            callback(
              new Error(
                "The deflate stream was closed while data was being processed"
              )
            );
          }
        }
      }
      /**
       *  Accept an extension negotiation offer.
       *
       * @param {Array} offers The extension negotiation offers
       * @return {Object} Accepted configuration
       * @private
       */
      acceptAsServer(offers) {
        const opts = this._options;
        const accepted = offers.find((params) => {
          if (opts.serverNoContextTakeover === false && params.server_no_context_takeover || params.server_max_window_bits && (opts.serverMaxWindowBits === false || typeof opts.serverMaxWindowBits === "number" && opts.serverMaxWindowBits > params.server_max_window_bits) || typeof opts.clientMaxWindowBits === "number" && (typeof params.client_max_window_bits === "number" ? opts.clientMaxWindowBits > params.client_max_window_bits : !params.client_max_window_bits)) {
            return false;
          }
          return true;
        });
        if (!accepted) {
          throw new Error("None of the extension offers can be accepted");
        }
        if (opts.serverNoContextTakeover) {
          accepted.server_no_context_takeover = true;
        }
        if (opts.clientNoContextTakeover) {
          accepted.client_no_context_takeover = true;
        }
        if (typeof opts.serverMaxWindowBits === "number") {
          accepted.server_max_window_bits = opts.serverMaxWindowBits;
        }
        if (typeof opts.clientMaxWindowBits === "number") {
          accepted.client_max_window_bits = opts.clientMaxWindowBits;
        } else if (accepted.client_max_window_bits === true || opts.clientMaxWindowBits === false) {
          delete accepted.client_max_window_bits;
        }
        return accepted;
      }
      /**
       * Accept the extension negotiation response.
       *
       * @param {Array} response The extension negotiation response
       * @return {Object} Accepted configuration
       * @private
       */
      acceptAsClient(response) {
        const params = response[0];
        if (this._options.clientNoContextTakeover === false && params.client_no_context_takeover) {
          throw new Error('Unexpected parameter "client_no_context_takeover"');
        }
        if (!params.client_max_window_bits) {
          if (typeof this._options.clientMaxWindowBits === "number") {
            params.client_max_window_bits = this._options.clientMaxWindowBits;
          }
        } else if (this._options.clientMaxWindowBits === false || typeof this._options.clientMaxWindowBits === "number" && params.client_max_window_bits > this._options.clientMaxWindowBits) {
          throw new Error(
            'Unexpected or invalid parameter "client_max_window_bits"'
          );
        }
        return params;
      }
      /**
       * Normalize parameters.
       *
       * @param {Array} configurations The extension negotiation offers/response
       * @return {Array} The offers/response with normalized parameters
       * @private
       */
      normalizeParams(configurations) {
        configurations.forEach((params) => {
          Object.keys(params).forEach((key) => {
            let value = params[key];
            if (value.length > 1) {
              throw new Error(`Parameter "${key}" must have only a single value`);
            }
            value = value[0];
            if (key === "client_max_window_bits") {
              if (value !== true) {
                if (!windowBitsRegex.test(value)) {
                  throw new TypeError(
                    `Invalid value for parameter "${key}": ${value}`
                  );
                }
                value = +value;
              } else if (!this._isServer) {
                throw new TypeError(
                  `Invalid value for parameter "${key}": ${value}`
                );
              }
            } else if (key === "server_max_window_bits") {
              if (!windowBitsRegex.test(value)) {
                throw new TypeError(
                  `Invalid value for parameter "${key}": ${value}`
                );
              }
              value = +value;
            } else if (key === "client_no_context_takeover" || key === "server_no_context_takeover") {
              if (value !== true) {
                throw new TypeError(
                  `Invalid value for parameter "${key}": ${value}`
                );
              }
            } else {
              throw new Error(`Unknown parameter "${key}"`);
            }
            params[key] = value;
          });
        });
        return configurations;
      }
      /**
       * Decompress data. Concurrency limited.
       *
       * @param {Buffer} data Compressed data
       * @param {Boolean} fin Specifies whether or not this is the last fragment
       * @param {Function} callback Callback
       * @public
       */
      decompress(data, fin, callback) {
        zlibLimiter.add((done) => {
          this._decompress(data, fin, (err, result) => {
            done();
            callback(err, result);
          });
        });
      }
      /**
       * Compress data. Concurrency limited.
       *
       * @param {(Buffer|String)} data Data to compress
       * @param {Boolean} fin Specifies whether or not this is the last fragment
       * @param {Function} callback Callback
       * @public
       */
      compress(data, fin, callback) {
        zlibLimiter.add((done) => {
          this._compress(data, fin, (err, result) => {
            done();
            callback(err, result);
          });
        });
      }
      /**
       * Decompress data.
       *
       * @param {Buffer} data Compressed data
       * @param {Boolean} fin Specifies whether or not this is the last fragment
       * @param {Function} callback Callback
       * @private
       */
      _decompress(data, fin, callback) {
        const endpoint = this._isServer ? "client" : "server";
        if (!this._inflate) {
          const key = `${endpoint}_max_window_bits`;
          const windowBits = typeof this.params[key] !== "number" ? zlib.Z_DEFAULT_WINDOWBITS : this.params[key];
          this._inflate = zlib.createInflateRaw({
            ...this._options.zlibInflateOptions,
            windowBits
          });
          this._inflate[kPerMessageDeflate] = this;
          this._inflate[kTotalLength] = 0;
          this._inflate[kBuffers] = [];
          this._inflate.on("error", inflateOnError);
          this._inflate.on("data", inflateOnData);
        }
        this._inflate[kCallback] = callback;
        this._inflate.write(data);
        if (fin) this._inflate.write(TRAILER);
        this._inflate.flush(() => {
          const err = this._inflate[kError];
          if (err) {
            this._inflate.close();
            this._inflate = null;
            callback(err);
            return;
          }
          const data2 = bufferUtil.concat(
            this._inflate[kBuffers],
            this._inflate[kTotalLength]
          );
          if (this._inflate._readableState.endEmitted) {
            this._inflate.close();
            this._inflate = null;
          } else {
            this._inflate[kTotalLength] = 0;
            this._inflate[kBuffers] = [];
            if (fin && this.params[`${endpoint}_no_context_takeover`]) {
              this._inflate.reset();
            }
          }
          callback(null, data2);
        });
      }
      /**
       * Compress data.
       *
       * @param {(Buffer|String)} data Data to compress
       * @param {Boolean} fin Specifies whether or not this is the last fragment
       * @param {Function} callback Callback
       * @private
       */
      _compress(data, fin, callback) {
        const endpoint = this._isServer ? "server" : "client";
        if (!this._deflate) {
          const key = `${endpoint}_max_window_bits`;
          const windowBits = typeof this.params[key] !== "number" ? zlib.Z_DEFAULT_WINDOWBITS : this.params[key];
          this._deflate = zlib.createDeflateRaw({
            ...this._options.zlibDeflateOptions,
            windowBits
          });
          this._deflate[kTotalLength] = 0;
          this._deflate[kBuffers] = [];
          this._deflate.on("data", deflateOnData);
        }
        this._deflate[kCallback] = callback;
        this._deflate.write(data);
        this._deflate.flush(zlib.Z_SYNC_FLUSH, () => {
          if (!this._deflate) {
            return;
          }
          let data2 = bufferUtil.concat(
            this._deflate[kBuffers],
            this._deflate[kTotalLength]
          );
          if (fin) {
            data2 = new FastBuffer(data2.buffer, data2.byteOffset, data2.length - 4);
          }
          this._deflate[kCallback] = null;
          this._deflate[kTotalLength] = 0;
          this._deflate[kBuffers] = [];
          if (fin && this.params[`${endpoint}_no_context_takeover`]) {
            this._deflate.reset();
          }
          callback(null, data2);
        });
      }
    };
    module.exports = PerMessageDeflate2;
    function deflateOnData(chunk) {
      this[kBuffers].push(chunk);
      this[kTotalLength] += chunk.length;
    }
    function inflateOnData(chunk) {
      this[kTotalLength] += chunk.length;
      if (this[kPerMessageDeflate]._maxPayload < 1 || this[kTotalLength] <= this[kPerMessageDeflate]._maxPayload) {
        this[kBuffers].push(chunk);
        return;
      }
      this[kError] = new RangeError("Max payload size exceeded");
      this[kError].code = "WS_ERR_UNSUPPORTED_MESSAGE_LENGTH";
      this[kError][kStatusCode] = 1009;
      this.removeListener("data", inflateOnData);
      this.reset();
    }
    function inflateOnError(err) {
      this[kPerMessageDeflate]._inflate = null;
      if (this[kError]) {
        this[kCallback](this[kError]);
        return;
      }
      err[kStatusCode] = 1007;
      this[kCallback](err);
    }
  }
});

// node_modules/ws/lib/validation.js
var require_validation = __commonJS({
  "node_modules/ws/lib/validation.js"(exports, module) {
    "use strict";
    var { isUtf8 } = __require("buffer");
    var { hasBlob } = require_constants();
    var tokenChars = [
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      // 0 - 15
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      0,
      // 16 - 31
      0,
      1,
      0,
      1,
      1,
      1,
      1,
      1,
      0,
      0,
      1,
      1,
      0,
      1,
      1,
      0,
      // 32 - 47
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      0,
      0,
      0,
      0,
      0,
      0,
      // 48 - 63
      0,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      // 64 - 79
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      0,
      0,
      0,
      1,
      1,
      // 80 - 95
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      // 96 - 111
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      0,
      1,
      0,
      1,
      0
      // 112 - 127
    ];
    function isValidStatusCode(code) {
      return code >= 1e3 && code <= 1014 && code !== 1004 && code !== 1005 && code !== 1006 || code >= 3e3 && code <= 4999;
    }
    function _isValidUTF8(buf) {
      const len = buf.length;
      let i = 0;
      while (i < len) {
        if ((buf[i] & 128) === 0) {
          i++;
        } else if ((buf[i] & 224) === 192) {
          if (i + 1 === len || (buf[i + 1] & 192) !== 128 || (buf[i] & 254) === 192) {
            return false;
          }
          i += 2;
        } else if ((buf[i] & 240) === 224) {
          if (i + 2 >= len || (buf[i + 1] & 192) !== 128 || (buf[i + 2] & 192) !== 128 || buf[i] === 224 && (buf[i + 1] & 224) === 128 || // Overlong
          buf[i] === 237 && (buf[i + 1] & 224) === 160) {
            return false;
          }
          i += 3;
        } else if ((buf[i] & 248) === 240) {
          if (i + 3 >= len || (buf[i + 1] & 192) !== 128 || (buf[i + 2] & 192) !== 128 || (buf[i + 3] & 192) !== 128 || buf[i] === 240 && (buf[i + 1] & 240) === 128 || // Overlong
          buf[i] === 244 && buf[i + 1] > 143 || buf[i] > 244) {
            return false;
          }
          i += 4;
        } else {
          return false;
        }
      }
      return true;
    }
    function isBlob(value) {
      return hasBlob && typeof value === "object" && typeof value.arrayBuffer === "function" && typeof value.type === "string" && typeof value.stream === "function" && (value[Symbol.toStringTag] === "Blob" || value[Symbol.toStringTag] === "File");
    }
    module.exports = {
      isBlob,
      isValidStatusCode,
      isValidUTF8: _isValidUTF8,
      tokenChars
    };
    if (isUtf8) {
      module.exports.isValidUTF8 = function(buf) {
        return buf.length < 24 ? _isValidUTF8(buf) : isUtf8(buf);
      };
    } else if (!process.env.WS_NO_UTF_8_VALIDATE) {
      try {
        const isValidUTF8 = __require("utf-8-validate");
        module.exports.isValidUTF8 = function(buf) {
          return buf.length < 32 ? _isValidUTF8(buf) : isValidUTF8(buf);
        };
      } catch (e) {
      }
    }
  }
});

// node_modules/ws/lib/receiver.js
var require_receiver = __commonJS({
  "node_modules/ws/lib/receiver.js"(exports, module) {
    "use strict";
    var { Writable } = __require("stream");
    var PerMessageDeflate2 = require_permessage_deflate();
    var {
      BINARY_TYPES,
      EMPTY_BUFFER,
      kStatusCode,
      kWebSocket
    } = require_constants();
    var { concat, toArrayBuffer, unmask } = require_buffer_util();
    var { isValidStatusCode, isValidUTF8 } = require_validation();
    var FastBuffer = Buffer[Symbol.species];
    var GET_INFO = 0;
    var GET_PAYLOAD_LENGTH_16 = 1;
    var GET_PAYLOAD_LENGTH_64 = 2;
    var GET_MASK = 3;
    var GET_DATA = 4;
    var INFLATING = 5;
    var DEFER_EVENT = 6;
    var Receiver2 = class extends Writable {
      /**
       * Creates a Receiver instance.
       *
       * @param {Object} [options] Options object
       * @param {Boolean} [options.allowSynchronousEvents=true] Specifies whether
       *     any of the `'message'`, `'ping'`, and `'pong'` events can be emitted
       *     multiple times in the same tick
       * @param {String} [options.binaryType=nodebuffer] The type for binary data
       * @param {Object} [options.extensions] An object containing the negotiated
       *     extensions
       * @param {Boolean} [options.isServer=false] Specifies whether to operate in
       *     client or server mode
       * @param {Number} [options.maxBufferedChunks=0] The maximum number of
       *     buffered data chunks
       * @param {Number} [options.maxFragments=0] The maximum number of message
       *     fragments
       * @param {Number} [options.maxPayload=0] The maximum allowed message length
       * @param {Boolean} [options.skipUTF8Validation=false] Specifies whether or
       *     not to skip UTF-8 validation for text and close messages
       */
      constructor(options = {}) {
        super();
        this._allowSynchronousEvents = options.allowSynchronousEvents !== void 0 ? options.allowSynchronousEvents : true;
        this._binaryType = options.binaryType || BINARY_TYPES[0];
        this._extensions = options.extensions || {};
        this._isServer = !!options.isServer;
        this._maxBufferedChunks = options.maxBufferedChunks | 0;
        this._maxFragments = options.maxFragments | 0;
        this._maxPayload = options.maxPayload | 0;
        this._skipUTF8Validation = !!options.skipUTF8Validation;
        this[kWebSocket] = void 0;
        this._bufferedBytes = 0;
        this._buffers = [];
        this._compressed = false;
        this._payloadLength = 0;
        this._mask = void 0;
        this._fragmented = 0;
        this._masked = false;
        this._fin = false;
        this._opcode = 0;
        this._totalPayloadLength = 0;
        this._messageLength = 0;
        this._numFragments = 0;
        this._fragments = [];
        this._errored = false;
        this._loop = false;
        this._state = GET_INFO;
      }
      /**
       * Implements `Writable.prototype._write()`.
       *
       * @param {Buffer} chunk The chunk of data to write
       * @param {String} encoding The character encoding of `chunk`
       * @param {Function} cb Callback
       * @private
       */
      _write(chunk, encoding, cb) {
        if (this._opcode === 8 && this._state == GET_INFO) return cb();
        if (this._maxBufferedChunks > 0 && this._buffers.length >= this._maxBufferedChunks) {
          cb(
            this.createError(
              RangeError,
              "Too many buffered chunks",
              false,
              1008,
              "WS_ERR_TOO_MANY_BUFFERED_PARTS"
            )
          );
          return;
        }
        this._bufferedBytes += chunk.length;
        this._buffers.push(chunk);
        this.startLoop(cb);
      }
      /**
       * Consumes `n` bytes from the buffered data.
       *
       * @param {Number} n The number of bytes to consume
       * @return {Buffer} The consumed bytes
       * @private
       */
      consume(n) {
        this._bufferedBytes -= n;
        if (n === this._buffers[0].length) return this._buffers.shift();
        if (n < this._buffers[0].length) {
          const buf = this._buffers[0];
          this._buffers[0] = new FastBuffer(
            buf.buffer,
            buf.byteOffset + n,
            buf.length - n
          );
          return new FastBuffer(buf.buffer, buf.byteOffset, n);
        }
        const dst = Buffer.allocUnsafe(n);
        do {
          const buf = this._buffers[0];
          const offset = dst.length - n;
          if (n >= buf.length) {
            dst.set(this._buffers.shift(), offset);
          } else {
            dst.set(new Uint8Array(buf.buffer, buf.byteOffset, n), offset);
            this._buffers[0] = new FastBuffer(
              buf.buffer,
              buf.byteOffset + n,
              buf.length - n
            );
          }
          n -= buf.length;
        } while (n > 0);
        return dst;
      }
      /**
       * Starts the parsing loop.
       *
       * @param {Function} cb Callback
       * @private
       */
      startLoop(cb) {
        this._loop = true;
        do {
          switch (this._state) {
            case GET_INFO:
              this.getInfo(cb);
              break;
            case GET_PAYLOAD_LENGTH_16:
              this.getPayloadLength16(cb);
              break;
            case GET_PAYLOAD_LENGTH_64:
              this.getPayloadLength64(cb);
              break;
            case GET_MASK:
              this.getMask();
              break;
            case GET_DATA:
              this.getData(cb);
              break;
            case INFLATING:
            case DEFER_EVENT:
              this._loop = false;
              return;
          }
        } while (this._loop);
        if (!this._errored) cb();
      }
      /**
       * Reads the first two bytes of a frame.
       *
       * @param {Function} cb Callback
       * @private
       */
      getInfo(cb) {
        if (this._bufferedBytes < 2) {
          this._loop = false;
          return;
        }
        let buf = this._buffers[0];
        if (buf.length > 2) {
          this._bufferedBytes -= 2;
          this._buffers[0] = new FastBuffer(
            buf.buffer,
            buf.byteOffset + 2,
            buf.length - 2
          );
        } else {
          buf = this.consume(2);
        }
        if ((buf[0] & 48) !== 0) {
          const error = this.createError(
            RangeError,
            "RSV2 and RSV3 must be clear",
            true,
            1002,
            "WS_ERR_UNEXPECTED_RSV_2_3"
          );
          cb(error);
          return;
        }
        const compressed = (buf[0] & 64) === 64;
        if (compressed && !this._extensions[PerMessageDeflate2.extensionName]) {
          const error = this.createError(
            RangeError,
            "RSV1 must be clear",
            true,
            1002,
            "WS_ERR_UNEXPECTED_RSV_1"
          );
          cb(error);
          return;
        }
        this._fin = (buf[0] & 128) === 128;
        this._opcode = buf[0] & 15;
        this._payloadLength = buf[1] & 127;
        if (this._opcode === 0) {
          if (compressed) {
            const error = this.createError(
              RangeError,
              "RSV1 must be clear",
              true,
              1002,
              "WS_ERR_UNEXPECTED_RSV_1"
            );
            cb(error);
            return;
          }
          if (!this._fragmented) {
            const error = this.createError(
              RangeError,
              "invalid opcode 0",
              true,
              1002,
              "WS_ERR_INVALID_OPCODE"
            );
            cb(error);
            return;
          }
          this._opcode = this._fragmented;
        } else if (this._opcode === 1 || this._opcode === 2) {
          if (this._fragmented) {
            const error = this.createError(
              RangeError,
              `invalid opcode ${this._opcode}`,
              true,
              1002,
              "WS_ERR_INVALID_OPCODE"
            );
            cb(error);
            return;
          }
          this._compressed = compressed;
        } else if (this._opcode > 7 && this._opcode < 11) {
          if (!this._fin) {
            const error = this.createError(
              RangeError,
              "FIN must be set",
              true,
              1002,
              "WS_ERR_EXPECTED_FIN"
            );
            cb(error);
            return;
          }
          if (compressed) {
            const error = this.createError(
              RangeError,
              "RSV1 must be clear",
              true,
              1002,
              "WS_ERR_UNEXPECTED_RSV_1"
            );
            cb(error);
            return;
          }
          if (this._payloadLength > 125 || this._opcode === 8 && this._payloadLength === 1) {
            const error = this.createError(
              RangeError,
              `invalid payload length ${this._payloadLength}`,
              true,
              1002,
              "WS_ERR_INVALID_CONTROL_PAYLOAD_LENGTH"
            );
            cb(error);
            return;
          }
        } else {
          const error = this.createError(
            RangeError,
            `invalid opcode ${this._opcode}`,
            true,
            1002,
            "WS_ERR_INVALID_OPCODE"
          );
          cb(error);
          return;
        }
        if (!this._fin && !this._fragmented) this._fragmented = this._opcode;
        this._masked = (buf[1] & 128) === 128;
        if (this._isServer) {
          if (!this._masked) {
            const error = this.createError(
              RangeError,
              "MASK must be set",
              true,
              1002,
              "WS_ERR_EXPECTED_MASK"
            );
            cb(error);
            return;
          }
        } else if (this._masked) {
          const error = this.createError(
            RangeError,
            "MASK must be clear",
            true,
            1002,
            "WS_ERR_UNEXPECTED_MASK"
          );
          cb(error);
          return;
        }
        if (this._payloadLength === 126) this._state = GET_PAYLOAD_LENGTH_16;
        else if (this._payloadLength === 127) this._state = GET_PAYLOAD_LENGTH_64;
        else this.haveLength(cb);
      }
      /**
       * Gets extended payload length (7+16).
       *
       * @param {Function} cb Callback
       * @private
       */
      getPayloadLength16(cb) {
        if (this._bufferedBytes < 2) {
          this._loop = false;
          return;
        }
        this._payloadLength = this.consume(2).readUInt16BE(0);
        this.haveLength(cb);
      }
      /**
       * Gets extended payload length (7+64).
       *
       * @param {Function} cb Callback
       * @private
       */
      getPayloadLength64(cb) {
        if (this._bufferedBytes < 8) {
          this._loop = false;
          return;
        }
        const buf = this.consume(8);
        const num = buf.readUInt32BE(0);
        if (num > Math.pow(2, 53 - 32) - 1) {
          const error = this.createError(
            RangeError,
            "Unsupported WebSocket frame: payload length > 2^53 - 1",
            false,
            1009,
            "WS_ERR_UNSUPPORTED_DATA_PAYLOAD_LENGTH"
          );
          cb(error);
          return;
        }
        this._payloadLength = num * Math.pow(2, 32) + buf.readUInt32BE(4);
        this.haveLength(cb);
      }
      /**
       * Payload length has been read.
       *
       * @param {Function} cb Callback
       * @private
       */
      haveLength(cb) {
        if (this._payloadLength && this._opcode < 8) {
          this._totalPayloadLength += this._payloadLength;
          if (this._totalPayloadLength > this._maxPayload && this._maxPayload > 0) {
            const error = this.createError(
              RangeError,
              "Max payload size exceeded",
              false,
              1009,
              "WS_ERR_UNSUPPORTED_MESSAGE_LENGTH"
            );
            cb(error);
            return;
          }
        }
        if (this._masked) this._state = GET_MASK;
        else this._state = GET_DATA;
      }
      /**
       * Reads mask bytes.
       *
       * @private
       */
      getMask() {
        if (this._bufferedBytes < 4) {
          this._loop = false;
          return;
        }
        this._mask = this.consume(4);
        this._state = GET_DATA;
      }
      /**
       * Reads data bytes.
       *
       * @param {Function} cb Callback
       * @private
       */
      getData(cb) {
        let data = EMPTY_BUFFER;
        if (this._payloadLength) {
          if (this._bufferedBytes < this._payloadLength) {
            this._loop = false;
            return;
          }
          data = this.consume(this._payloadLength);
          if (this._masked && (this._mask[0] | this._mask[1] | this._mask[2] | this._mask[3]) !== 0) {
            unmask(data, this._mask);
          }
        }
        this._mask = void 0;
        if (this._opcode > 7) {
          this.controlMessage(data, cb);
          return;
        }
        if (this._maxFragments > 0 && ++this._numFragments > this._maxFragments) {
          const error = this.createError(
            RangeError,
            "Too many message fragments",
            false,
            1008,
            "WS_ERR_TOO_MANY_BUFFERED_PARTS"
          );
          cb(error);
          return;
        }
        if (this._compressed) {
          this._state = INFLATING;
          this.decompress(data, cb);
          return;
        }
        if (data.length) {
          this._messageLength = this._totalPayloadLength;
          this._fragments.push(data);
        }
        this.dataMessage(cb);
      }
      /**
       * Decompresses data.
       *
       * @param {Buffer} data Compressed data
       * @param {Function} cb Callback
       * @private
       */
      decompress(data, cb) {
        const perMessageDeflate = this._extensions[PerMessageDeflate2.extensionName];
        perMessageDeflate.decompress(data, this._fin, (err, buf) => {
          if (err) return cb(err);
          if (buf.length) {
            this._messageLength += buf.length;
            if (this._messageLength > this._maxPayload && this._maxPayload > 0) {
              const error = this.createError(
                RangeError,
                "Max payload size exceeded",
                false,
                1009,
                "WS_ERR_UNSUPPORTED_MESSAGE_LENGTH"
              );
              cb(error);
              return;
            }
            this._fragments.push(buf);
          }
          this.dataMessage(cb);
          if (this._state === GET_INFO) this.startLoop(cb);
        });
      }
      /**
       * Handles a data message.
       *
       * @param {Function} cb Callback
       * @private
       */
      dataMessage(cb) {
        if (!this._fin) {
          this._state = GET_INFO;
          return;
        }
        const messageLength = this._messageLength;
        const fragments = this._fragments;
        this._totalPayloadLength = 0;
        this._messageLength = 0;
        this._fragmented = 0;
        this._numFragments = 0;
        this._fragments = [];
        if (this._opcode === 2) {
          let data;
          if (this._binaryType === "nodebuffer") {
            data = concat(fragments, messageLength);
          } else if (this._binaryType === "arraybuffer") {
            data = toArrayBuffer(concat(fragments, messageLength));
          } else if (this._binaryType === "blob") {
            data = new Blob(fragments);
          } else {
            data = fragments;
          }
          if (this._allowSynchronousEvents) {
            this.emit("message", data, true);
            this._state = GET_INFO;
          } else {
            this._state = DEFER_EVENT;
            setImmediate(() => {
              this.emit("message", data, true);
              this._state = GET_INFO;
              this.startLoop(cb);
            });
          }
        } else {
          const buf = concat(fragments, messageLength);
          if (!this._skipUTF8Validation && !isValidUTF8(buf)) {
            const error = this.createError(
              Error,
              "invalid UTF-8 sequence",
              true,
              1007,
              "WS_ERR_INVALID_UTF8"
            );
            cb(error);
            return;
          }
          if (this._state === INFLATING || this._allowSynchronousEvents) {
            this.emit("message", buf, false);
            this._state = GET_INFO;
          } else {
            this._state = DEFER_EVENT;
            setImmediate(() => {
              this.emit("message", buf, false);
              this._state = GET_INFO;
              this.startLoop(cb);
            });
          }
        }
      }
      /**
       * Handles a control message.
       *
       * @param {Buffer} data Data to handle
       * @return {(Error|RangeError|undefined)} A possible error
       * @private
       */
      controlMessage(data, cb) {
        if (this._opcode === 8) {
          if (data.length === 0) {
            this._loop = false;
            this.emit("conclude", 1005, EMPTY_BUFFER);
            this.end();
          } else {
            const code = data.readUInt16BE(0);
            if (!isValidStatusCode(code)) {
              const error = this.createError(
                RangeError,
                `invalid status code ${code}`,
                true,
                1002,
                "WS_ERR_INVALID_CLOSE_CODE"
              );
              cb(error);
              return;
            }
            const buf = new FastBuffer(
              data.buffer,
              data.byteOffset + 2,
              data.length - 2
            );
            if (!this._skipUTF8Validation && !isValidUTF8(buf)) {
              const error = this.createError(
                Error,
                "invalid UTF-8 sequence",
                true,
                1007,
                "WS_ERR_INVALID_UTF8"
              );
              cb(error);
              return;
            }
            this._loop = false;
            this.emit("conclude", code, buf);
            this.end();
          }
          this._state = GET_INFO;
          return;
        }
        if (this._allowSynchronousEvents) {
          this.emit(this._opcode === 9 ? "ping" : "pong", data);
          this._state = GET_INFO;
        } else {
          this._state = DEFER_EVENT;
          setImmediate(() => {
            this.emit(this._opcode === 9 ? "ping" : "pong", data);
            this._state = GET_INFO;
            this.startLoop(cb);
          });
        }
      }
      /**
       * Builds an error object.
       *
       * @param {function(new:Error|RangeError)} ErrorCtor The error constructor
       * @param {String} message The error message
       * @param {Boolean} prefix Specifies whether or not to add a default prefix to
       *     `message`
       * @param {Number} statusCode The status code
       * @param {String} errorCode The exposed error code
       * @return {(Error|RangeError)} The error
       * @private
       */
      createError(ErrorCtor, message, prefix, statusCode, errorCode) {
        this._loop = false;
        this._errored = true;
        const err = new ErrorCtor(
          prefix ? `Invalid WebSocket frame: ${message}` : message
        );
        Error.captureStackTrace(err, this.createError);
        err.code = errorCode;
        err[kStatusCode] = statusCode;
        return err;
      }
    };
    module.exports = Receiver2;
  }
});

// node_modules/ws/lib/sender.js
var require_sender = __commonJS({
  "node_modules/ws/lib/sender.js"(exports, module) {
    "use strict";
    var { Duplex } = __require("stream");
    var { randomFillSync } = __require("crypto");
    var {
      types: { isUint8Array }
    } = __require("util");
    var PerMessageDeflate2 = require_permessage_deflate();
    var { EMPTY_BUFFER, kWebSocket, NOOP } = require_constants();
    var { isBlob, isValidStatusCode } = require_validation();
    var { mask: applyMask, toBuffer } = require_buffer_util();
    var kByteLength = /* @__PURE__ */ Symbol("kByteLength");
    var maskBuffer = Buffer.alloc(4);
    var RANDOM_POOL_SIZE = 8 * 1024;
    var randomPool;
    var randomPoolPointer = RANDOM_POOL_SIZE;
    var DEFAULT = 0;
    var DEFLATING = 1;
    var GET_BLOB_DATA = 2;
    var Sender2 = class _Sender {
      /**
       * Creates a Sender instance.
       *
       * @param {Duplex} socket The connection socket
       * @param {Object} [extensions] An object containing the negotiated extensions
       * @param {Function} [generateMask] The function used to generate the masking
       *     key
       */
      constructor(socket, extensions, generateMask) {
        this._extensions = extensions || {};
        if (generateMask) {
          this._generateMask = generateMask;
          this._maskBuffer = Buffer.alloc(4);
        }
        this._socket = socket;
        this._firstFragment = true;
        this._compress = false;
        this._bufferedBytes = 0;
        this._queue = [];
        this._state = DEFAULT;
        this.onerror = NOOP;
        this[kWebSocket] = void 0;
      }
      /**
       * Frames a piece of data according to the HyBi WebSocket protocol.
       *
       * @param {(Buffer|String)} data The data to frame
       * @param {Object} options Options object
       * @param {Boolean} [options.fin=false] Specifies whether or not to set the
       *     FIN bit
       * @param {Function} [options.generateMask] The function used to generate the
       *     masking key
       * @param {Boolean} [options.mask=false] Specifies whether or not to mask
       *     `data`
       * @param {Buffer} [options.maskBuffer] The buffer used to store the masking
       *     key
       * @param {Number} options.opcode The opcode
       * @param {Boolean} [options.readOnly=false] Specifies whether `data` can be
       *     modified
       * @param {Boolean} [options.rsv1=false] Specifies whether or not to set the
       *     RSV1 bit
       * @return {(Buffer|String)[]} The framed data
       * @public
       */
      static frame(data, options) {
        let mask;
        let merge = false;
        let offset = 2;
        let skipMasking = false;
        if (options.mask) {
          mask = options.maskBuffer || maskBuffer;
          if (options.generateMask) {
            options.generateMask(mask);
          } else {
            if (randomPoolPointer === RANDOM_POOL_SIZE) {
              if (randomPool === void 0) {
                randomPool = Buffer.alloc(RANDOM_POOL_SIZE);
              }
              randomFillSync(randomPool, 0, RANDOM_POOL_SIZE);
              randomPoolPointer = 0;
            }
            mask[0] = randomPool[randomPoolPointer++];
            mask[1] = randomPool[randomPoolPointer++];
            mask[2] = randomPool[randomPoolPointer++];
            mask[3] = randomPool[randomPoolPointer++];
          }
          skipMasking = (mask[0] | mask[1] | mask[2] | mask[3]) === 0;
          offset = 6;
        }
        let dataLength;
        if (typeof data === "string") {
          if ((!options.mask || skipMasking) && options[kByteLength] !== void 0) {
            dataLength = options[kByteLength];
          } else {
            data = Buffer.from(data);
            dataLength = data.length;
          }
        } else {
          dataLength = data.length;
          merge = options.mask && options.readOnly && !skipMasking;
        }
        let payloadLength = dataLength;
        if (dataLength >= 65536) {
          offset += 8;
          payloadLength = 127;
        } else if (dataLength > 125) {
          offset += 2;
          payloadLength = 126;
        }
        const target = Buffer.allocUnsafe(merge ? dataLength + offset : offset);
        target[0] = options.fin ? options.opcode | 128 : options.opcode;
        if (options.rsv1) target[0] |= 64;
        target[1] = payloadLength;
        if (payloadLength === 126) {
          target.writeUInt16BE(dataLength, 2);
        } else if (payloadLength === 127) {
          target[2] = target[3] = 0;
          target.writeUIntBE(dataLength, 4, 6);
        }
        if (!options.mask) {
          return dataLength ? [target, data] : [target];
        }
        target[1] |= 128;
        target[offset - 4] = mask[0];
        target[offset - 3] = mask[1];
        target[offset - 2] = mask[2];
        target[offset - 1] = mask[3];
        if (!dataLength) return [target];
        if (skipMasking) return [target, data];
        if (merge) {
          applyMask(data, mask, target, offset, dataLength);
          return [target];
        }
        applyMask(data, mask, data, 0, dataLength);
        return [target, data];
      }
      /**
       * Sends a close message to the other peer.
       *
       * @param {Number} [code] The status code component of the body
       * @param {(String|Buffer)} [data] The message component of the body
       * @param {Boolean} [mask=false] Specifies whether or not to mask the message
       * @param {Function} [cb] Callback
       * @public
       */
      close(code, data, mask, cb) {
        let buf;
        if (code === void 0) {
          buf = EMPTY_BUFFER;
        } else if (typeof code !== "number" || !isValidStatusCode(code)) {
          throw new TypeError("First argument must be a valid error code number");
        } else if (data === void 0 || !data.length) {
          buf = Buffer.allocUnsafe(2);
          buf.writeUInt16BE(code, 0);
        } else {
          const length = Buffer.byteLength(data);
          if (length > 123) {
            throw new RangeError("The message must not be greater than 123 bytes");
          }
          buf = Buffer.allocUnsafe(2 + length);
          buf.writeUInt16BE(code, 0);
          if (typeof data === "string") {
            buf.write(data, 2);
          } else if (isUint8Array(data)) {
            buf.set(data, 2);
          } else {
            throw new TypeError("Second argument must be a string or a Uint8Array");
          }
        }
        const options = {
          [kByteLength]: buf.length,
          fin: true,
          generateMask: this._generateMask,
          mask,
          maskBuffer: this._maskBuffer,
          opcode: 8,
          readOnly: false,
          rsv1: false
        };
        if (this._state !== DEFAULT) {
          this.enqueue([this.dispatch, buf, false, options, cb]);
        } else {
          this.sendFrame(_Sender.frame(buf, options), cb);
        }
      }
      /**
       * Sends a ping message to the other peer.
       *
       * @param {*} data The message to send
       * @param {Boolean} [mask=false] Specifies whether or not to mask `data`
       * @param {Function} [cb] Callback
       * @public
       */
      ping(data, mask, cb) {
        let byteLength2;
        let readOnly;
        if (typeof data === "string") {
          byteLength2 = Buffer.byteLength(data);
          readOnly = false;
        } else if (isBlob(data)) {
          byteLength2 = data.size;
          readOnly = false;
        } else {
          data = toBuffer(data);
          byteLength2 = data.length;
          readOnly = toBuffer.readOnly;
        }
        if (byteLength2 > 125) {
          throw new RangeError("The data size must not be greater than 125 bytes");
        }
        const options = {
          [kByteLength]: byteLength2,
          fin: true,
          generateMask: this._generateMask,
          mask,
          maskBuffer: this._maskBuffer,
          opcode: 9,
          readOnly,
          rsv1: false
        };
        if (isBlob(data)) {
          if (this._state !== DEFAULT) {
            this.enqueue([this.getBlobData, data, false, options, cb]);
          } else {
            this.getBlobData(data, false, options, cb);
          }
        } else if (this._state !== DEFAULT) {
          this.enqueue([this.dispatch, data, false, options, cb]);
        } else {
          this.sendFrame(_Sender.frame(data, options), cb);
        }
      }
      /**
       * Sends a pong message to the other peer.
       *
       * @param {*} data The message to send
       * @param {Boolean} [mask=false] Specifies whether or not to mask `data`
       * @param {Function} [cb] Callback
       * @public
       */
      pong(data, mask, cb) {
        let byteLength2;
        let readOnly;
        if (typeof data === "string") {
          byteLength2 = Buffer.byteLength(data);
          readOnly = false;
        } else if (isBlob(data)) {
          byteLength2 = data.size;
          readOnly = false;
        } else {
          data = toBuffer(data);
          byteLength2 = data.length;
          readOnly = toBuffer.readOnly;
        }
        if (byteLength2 > 125) {
          throw new RangeError("The data size must not be greater than 125 bytes");
        }
        const options = {
          [kByteLength]: byteLength2,
          fin: true,
          generateMask: this._generateMask,
          mask,
          maskBuffer: this._maskBuffer,
          opcode: 10,
          readOnly,
          rsv1: false
        };
        if (isBlob(data)) {
          if (this._state !== DEFAULT) {
            this.enqueue([this.getBlobData, data, false, options, cb]);
          } else {
            this.getBlobData(data, false, options, cb);
          }
        } else if (this._state !== DEFAULT) {
          this.enqueue([this.dispatch, data, false, options, cb]);
        } else {
          this.sendFrame(_Sender.frame(data, options), cb);
        }
      }
      /**
       * Sends a data message to the other peer.
       *
       * @param {*} data The message to send
       * @param {Object} options Options object
       * @param {Boolean} [options.binary=false] Specifies whether `data` is binary
       *     or text
       * @param {Boolean} [options.compress=false] Specifies whether or not to
       *     compress `data`
       * @param {Boolean} [options.fin=false] Specifies whether the fragment is the
       *     last one
       * @param {Boolean} [options.mask=false] Specifies whether or not to mask
       *     `data`
       * @param {Function} [cb] Callback
       * @public
       */
      send(data, options, cb) {
        const perMessageDeflate = this._extensions[PerMessageDeflate2.extensionName];
        let opcode = options.binary ? 2 : 1;
        let rsv1 = options.compress;
        let byteLength2;
        let readOnly;
        if (typeof data === "string") {
          byteLength2 = Buffer.byteLength(data);
          readOnly = false;
        } else if (isBlob(data)) {
          byteLength2 = data.size;
          readOnly = false;
        } else {
          data = toBuffer(data);
          byteLength2 = data.length;
          readOnly = toBuffer.readOnly;
        }
        if (this._firstFragment) {
          this._firstFragment = false;
          if (rsv1 && perMessageDeflate && perMessageDeflate.params[perMessageDeflate._isServer ? "server_no_context_takeover" : "client_no_context_takeover"]) {
            rsv1 = byteLength2 >= perMessageDeflate._threshold;
          }
          this._compress = rsv1;
        } else {
          rsv1 = false;
          opcode = 0;
        }
        if (options.fin) this._firstFragment = true;
        const opts = {
          [kByteLength]: byteLength2,
          fin: options.fin,
          generateMask: this._generateMask,
          mask: options.mask,
          maskBuffer: this._maskBuffer,
          opcode,
          readOnly,
          rsv1
        };
        if (isBlob(data)) {
          if (this._state !== DEFAULT) {
            this.enqueue([this.getBlobData, data, this._compress, opts, cb]);
          } else {
            this.getBlobData(data, this._compress, opts, cb);
          }
        } else if (this._state !== DEFAULT) {
          this.enqueue([this.dispatch, data, this._compress, opts, cb]);
        } else {
          this.dispatch(data, this._compress, opts, cb);
        }
      }
      /**
       * Gets the contents of a blob as binary data.
       *
       * @param {Blob} blob The blob
       * @param {Boolean} [compress=false] Specifies whether or not to compress
       *     the data
       * @param {Object} options Options object
       * @param {Boolean} [options.fin=false] Specifies whether or not to set the
       *     FIN bit
       * @param {Function} [options.generateMask] The function used to generate the
       *     masking key
       * @param {Boolean} [options.mask=false] Specifies whether or not to mask
       *     `data`
       * @param {Buffer} [options.maskBuffer] The buffer used to store the masking
       *     key
       * @param {Number} options.opcode The opcode
       * @param {Boolean} [options.readOnly=false] Specifies whether `data` can be
       *     modified
       * @param {Boolean} [options.rsv1=false] Specifies whether or not to set the
       *     RSV1 bit
       * @param {Function} [cb] Callback
       * @private
       */
      getBlobData(blob, compress, options, cb) {
        this._bufferedBytes += options[kByteLength];
        this._state = GET_BLOB_DATA;
        blob.arrayBuffer().then((arrayBuffer) => {
          if (this._socket.destroyed) {
            const err = new Error(
              "The socket was closed while the blob was being read"
            );
            process.nextTick(callCallbacks, this, err, cb);
            return;
          }
          this._bufferedBytes -= options[kByteLength];
          const data = toBuffer(arrayBuffer);
          if (!compress) {
            this._state = DEFAULT;
            this.sendFrame(_Sender.frame(data, options), cb);
            this.dequeue();
          } else {
            this.dispatch(data, compress, options, cb);
          }
        }).catch((err) => {
          process.nextTick(onError, this, err, cb);
        });
      }
      /**
       * Dispatches a message.
       *
       * @param {(Buffer|String)} data The message to send
       * @param {Boolean} [compress=false] Specifies whether or not to compress
       *     `data`
       * @param {Object} options Options object
       * @param {Boolean} [options.fin=false] Specifies whether or not to set the
       *     FIN bit
       * @param {Function} [options.generateMask] The function used to generate the
       *     masking key
       * @param {Boolean} [options.mask=false] Specifies whether or not to mask
       *     `data`
       * @param {Buffer} [options.maskBuffer] The buffer used to store the masking
       *     key
       * @param {Number} options.opcode The opcode
       * @param {Boolean} [options.readOnly=false] Specifies whether `data` can be
       *     modified
       * @param {Boolean} [options.rsv1=false] Specifies whether or not to set the
       *     RSV1 bit
       * @param {Function} [cb] Callback
       * @private
       */
      dispatch(data, compress, options, cb) {
        if (!compress) {
          this.sendFrame(_Sender.frame(data, options), cb);
          return;
        }
        const perMessageDeflate = this._extensions[PerMessageDeflate2.extensionName];
        this._bufferedBytes += options[kByteLength];
        this._state = DEFLATING;
        perMessageDeflate.compress(data, options.fin, (_, buf) => {
          if (this._socket.destroyed) {
            const err = new Error(
              "The socket was closed while data was being compressed"
            );
            callCallbacks(this, err, cb);
            return;
          }
          this._bufferedBytes -= options[kByteLength];
          this._state = DEFAULT;
          options.readOnly = false;
          this.sendFrame(_Sender.frame(buf, options), cb);
          this.dequeue();
        });
      }
      /**
       * Executes queued send operations.
       *
       * @private
       */
      dequeue() {
        while (this._state === DEFAULT && this._queue.length) {
          const params = this._queue.shift();
          this._bufferedBytes -= params[3][kByteLength];
          Reflect.apply(params[0], this, params.slice(1));
        }
      }
      /**
       * Enqueues a send operation.
       *
       * @param {Array} params Send operation parameters.
       * @private
       */
      enqueue(params) {
        this._bufferedBytes += params[3][kByteLength];
        this._queue.push(params);
      }
      /**
       * Sends a frame.
       *
       * @param {(Buffer | String)[]} list The frame to send
       * @param {Function} [cb] Callback
       * @private
       */
      sendFrame(list2, cb) {
        if (list2.length === 2) {
          this._socket.cork();
          this._socket.write(list2[0]);
          this._socket.write(list2[1], cb);
          this._socket.uncork();
        } else {
          this._socket.write(list2[0], cb);
        }
      }
    };
    module.exports = Sender2;
    function callCallbacks(sender, err, cb) {
      if (typeof cb === "function") cb(err);
      for (let i = 0; i < sender._queue.length; i++) {
        const params = sender._queue[i];
        const callback = params[params.length - 1];
        if (typeof callback === "function") callback(err);
      }
    }
    function onError(sender, err, cb) {
      callCallbacks(sender, err, cb);
      sender.onerror(err);
    }
  }
});

// node_modules/ws/lib/event-target.js
var require_event_target = __commonJS({
  "node_modules/ws/lib/event-target.js"(exports, module) {
    "use strict";
    var { kForOnEventAttribute, kListener } = require_constants();
    var kCode = /* @__PURE__ */ Symbol("kCode");
    var kData = /* @__PURE__ */ Symbol("kData");
    var kError = /* @__PURE__ */ Symbol("kError");
    var kMessage = /* @__PURE__ */ Symbol("kMessage");
    var kReason = /* @__PURE__ */ Symbol("kReason");
    var kTarget = /* @__PURE__ */ Symbol("kTarget");
    var kType = /* @__PURE__ */ Symbol("kType");
    var kWasClean = /* @__PURE__ */ Symbol("kWasClean");
    var Event = class {
      /**
       * Create a new `Event`.
       *
       * @param {String} type The name of the event
       * @throws {TypeError} If the `type` argument is not specified
       */
      constructor(type) {
        this[kTarget] = null;
        this[kType] = type;
      }
      /**
       * @type {*}
       */
      get target() {
        return this[kTarget];
      }
      /**
       * @type {String}
       */
      get type() {
        return this[kType];
      }
    };
    Object.defineProperty(Event.prototype, "target", { enumerable: true });
    Object.defineProperty(Event.prototype, "type", { enumerable: true });
    var CloseEvent = class extends Event {
      /**
       * Create a new `CloseEvent`.
       *
       * @param {String} type The name of the event
       * @param {Object} [options] A dictionary object that allows for setting
       *     attributes via object members of the same name
       * @param {Number} [options.code=0] The status code explaining why the
       *     connection was closed
       * @param {String} [options.reason=''] A human-readable string explaining why
       *     the connection was closed
       * @param {Boolean} [options.wasClean=false] Indicates whether or not the
       *     connection was cleanly closed
       */
      constructor(type, options = {}) {
        super(type);
        this[kCode] = options.code === void 0 ? 0 : options.code;
        this[kReason] = options.reason === void 0 ? "" : options.reason;
        this[kWasClean] = options.wasClean === void 0 ? false : options.wasClean;
      }
      /**
       * @type {Number}
       */
      get code() {
        return this[kCode];
      }
      /**
       * @type {String}
       */
      get reason() {
        return this[kReason];
      }
      /**
       * @type {Boolean}
       */
      get wasClean() {
        return this[kWasClean];
      }
    };
    Object.defineProperty(CloseEvent.prototype, "code", { enumerable: true });
    Object.defineProperty(CloseEvent.prototype, "reason", { enumerable: true });
    Object.defineProperty(CloseEvent.prototype, "wasClean", { enumerable: true });
    var ErrorEvent = class extends Event {
      /**
       * Create a new `ErrorEvent`.
       *
       * @param {String} type The name of the event
       * @param {Object} [options] A dictionary object that allows for setting
       *     attributes via object members of the same name
       * @param {*} [options.error=null] The error that generated this event
       * @param {String} [options.message=''] The error message
       */
      constructor(type, options = {}) {
        super(type);
        this[kError] = options.error === void 0 ? null : options.error;
        this[kMessage] = options.message === void 0 ? "" : options.message;
      }
      /**
       * @type {*}
       */
      get error() {
        return this[kError];
      }
      /**
       * @type {String}
       */
      get message() {
        return this[kMessage];
      }
    };
    Object.defineProperty(ErrorEvent.prototype, "error", { enumerable: true });
    Object.defineProperty(ErrorEvent.prototype, "message", { enumerable: true });
    var MessageEvent = class extends Event {
      /**
       * Create a new `MessageEvent`.
       *
       * @param {String} type The name of the event
       * @param {Object} [options] A dictionary object that allows for setting
       *     attributes via object members of the same name
       * @param {*} [options.data=null] The message content
       */
      constructor(type, options = {}) {
        super(type);
        this[kData] = options.data === void 0 ? null : options.data;
      }
      /**
       * @type {*}
       */
      get data() {
        return this[kData];
      }
    };
    Object.defineProperty(MessageEvent.prototype, "data", { enumerable: true });
    var EventTarget = {
      /**
       * Register an event listener.
       *
       * @param {String} type A string representing the event type to listen for
       * @param {(Function|Object)} handler The listener to add
       * @param {Object} [options] An options object specifies characteristics about
       *     the event listener
       * @param {Boolean} [options.once=false] A `Boolean` indicating that the
       *     listener should be invoked at most once after being added. If `true`,
       *     the listener would be automatically removed when invoked.
       * @public
       */
      addEventListener(type, handler, options = {}) {
        for (const listener of this.listeners(type)) {
          if (!options[kForOnEventAttribute] && listener[kListener] === handler && !listener[kForOnEventAttribute]) {
            return;
          }
        }
        let wrapper;
        if (type === "message") {
          wrapper = function onMessage(data, isBinary) {
            const event = new MessageEvent("message", {
              data: isBinary ? data : data.toString()
            });
            event[kTarget] = this;
            callListener(handler, this, event);
          };
        } else if (type === "close") {
          wrapper = function onClose(code, message) {
            const event = new CloseEvent("close", {
              code,
              reason: message.toString(),
              wasClean: this._closeFrameReceived && this._closeFrameSent
            });
            event[kTarget] = this;
            callListener(handler, this, event);
          };
        } else if (type === "error") {
          wrapper = function onError(error) {
            const event = new ErrorEvent("error", {
              error,
              message: error.message
            });
            event[kTarget] = this;
            callListener(handler, this, event);
          };
        } else if (type === "open") {
          wrapper = function onOpen() {
            const event = new Event("open");
            event[kTarget] = this;
            callListener(handler, this, event);
          };
        } else {
          return;
        }
        wrapper[kForOnEventAttribute] = !!options[kForOnEventAttribute];
        wrapper[kListener] = handler;
        if (options.once) {
          this.once(type, wrapper);
        } else {
          this.on(type, wrapper);
        }
      },
      /**
       * Remove an event listener.
       *
       * @param {String} type A string representing the event type to remove
       * @param {(Function|Object)} handler The listener to remove
       * @public
       */
      removeEventListener(type, handler) {
        for (const listener of this.listeners(type)) {
          if (listener[kListener] === handler && !listener[kForOnEventAttribute]) {
            this.removeListener(type, listener);
            break;
          }
        }
      }
    };
    module.exports = {
      CloseEvent,
      ErrorEvent,
      Event,
      EventTarget,
      MessageEvent
    };
    function callListener(listener, thisArg, event) {
      if (typeof listener === "object" && listener.handleEvent) {
        listener.handleEvent.call(listener, event);
      } else {
        listener.call(thisArg, event);
      }
    }
  }
});

// node_modules/ws/lib/extension.js
var require_extension = __commonJS({
  "node_modules/ws/lib/extension.js"(exports, module) {
    "use strict";
    var { tokenChars } = require_validation();
    function push(dest, name, elem) {
      if (dest[name] === void 0) dest[name] = [elem];
      else dest[name].push(elem);
    }
    function parse(header) {
      const offers = /* @__PURE__ */ Object.create(null);
      let params = /* @__PURE__ */ Object.create(null);
      let mustUnescape = false;
      let isEscaping = false;
      let inQuotes = false;
      let extensionName;
      let paramName;
      let start = -1;
      let code = -1;
      let end = -1;
      let i = 0;
      for (; i < header.length; i++) {
        code = header.charCodeAt(i);
        if (extensionName === void 0) {
          if (end === -1 && tokenChars[code] === 1) {
            if (start === -1) start = i;
          } else if (i !== 0 && (code === 32 || code === 9)) {
            if (end === -1 && start !== -1) end = i;
          } else if (code === 59 || code === 44) {
            if (start === -1) {
              throw new SyntaxError(`Unexpected character at index ${i}`);
            }
            if (end === -1) end = i;
            const name = header.slice(start, end);
            if (code === 44) {
              push(offers, name, params);
              params = /* @__PURE__ */ Object.create(null);
            } else {
              extensionName = name;
            }
            start = end = -1;
          } else {
            throw new SyntaxError(`Unexpected character at index ${i}`);
          }
        } else if (paramName === void 0) {
          if (end === -1 && tokenChars[code] === 1) {
            if (start === -1) start = i;
          } else if (code === 32 || code === 9) {
            if (end === -1 && start !== -1) end = i;
          } else if (code === 59 || code === 44) {
            if (start === -1) {
              throw new SyntaxError(`Unexpected character at index ${i}`);
            }
            if (end === -1) end = i;
            push(params, header.slice(start, end), true);
            if (code === 44) {
              push(offers, extensionName, params);
              params = /* @__PURE__ */ Object.create(null);
              extensionName = void 0;
            }
            start = end = -1;
          } else if (code === 61 && start !== -1 && end === -1) {
            paramName = header.slice(start, i);
            start = end = -1;
          } else {
            throw new SyntaxError(`Unexpected character at index ${i}`);
          }
        } else {
          if (isEscaping) {
            if (tokenChars[code] !== 1) {
              throw new SyntaxError(`Unexpected character at index ${i}`);
            }
            if (start === -1) start = i;
            else if (!mustUnescape) mustUnescape = true;
            isEscaping = false;
          } else if (inQuotes) {
            if (tokenChars[code] === 1) {
              if (start === -1) start = i;
            } else if (code === 34 && start !== -1) {
              inQuotes = false;
              end = i;
            } else if (code === 92) {
              isEscaping = true;
            } else {
              throw new SyntaxError(`Unexpected character at index ${i}`);
            }
          } else if (code === 34 && header.charCodeAt(i - 1) === 61) {
            inQuotes = true;
          } else if (end === -1 && tokenChars[code] === 1) {
            if (start === -1) start = i;
          } else if (start !== -1 && (code === 32 || code === 9)) {
            if (end === -1) end = i;
          } else if (code === 59 || code === 44) {
            if (start === -1) {
              throw new SyntaxError(`Unexpected character at index ${i}`);
            }
            if (end === -1) end = i;
            let value = header.slice(start, end);
            if (mustUnescape) {
              value = value.replace(/\\/g, "");
              mustUnescape = false;
            }
            push(params, paramName, value);
            if (code === 44) {
              push(offers, extensionName, params);
              params = /* @__PURE__ */ Object.create(null);
              extensionName = void 0;
            }
            paramName = void 0;
            start = end = -1;
          } else {
            throw new SyntaxError(`Unexpected character at index ${i}`);
          }
        }
      }
      if (start === -1 || inQuotes || code === 32 || code === 9) {
        throw new SyntaxError("Unexpected end of input");
      }
      if (end === -1) end = i;
      const token = header.slice(start, end);
      if (extensionName === void 0) {
        push(offers, token, params);
      } else {
        if (paramName === void 0) {
          push(params, token, true);
        } else if (mustUnescape) {
          push(params, paramName, token.replace(/\\/g, ""));
        } else {
          push(params, paramName, token);
        }
        push(offers, extensionName, params);
      }
      return offers;
    }
    function format(extensions) {
      return Object.keys(extensions).map((extension2) => {
        let configurations = extensions[extension2];
        if (!Array.isArray(configurations)) configurations = [configurations];
        return configurations.map((params) => {
          return [extension2].concat(
            Object.keys(params).map((k) => {
              let values = params[k];
              if (!Array.isArray(values)) values = [values];
              return values.map((v) => v === true ? k : `${k}=${v}`).join("; ");
            })
          ).join("; ");
        }).join(", ");
      }).join(", ");
    }
    module.exports = { format, parse };
  }
});

// node_modules/ws/lib/websocket.js
var require_websocket = __commonJS({
  "node_modules/ws/lib/websocket.js"(exports, module) {
    "use strict";
    var EventEmitter = __require("events");
    var https = __require("https");
    var http = __require("http");
    var net = __require("net");
    var querystring = __require("querystring");
    var tls = __require("tls");
    var { randomBytes: randomBytes7, createHash: createHash4 } = __require("crypto");
    var { Duplex, Readable: Readable2 } = __require("stream");
    var { URL: URL2 } = __require("url");
    var PerMessageDeflate2 = require_permessage_deflate();
    var Receiver2 = require_receiver();
    var Sender2 = require_sender();
    var { isBlob } = require_validation();
    var {
      BINARY_TYPES,
      CLOSE_TIMEOUT,
      EMPTY_BUFFER,
      GUID,
      kForOnEventAttribute,
      kListener,
      kStatusCode,
      kWebSocket,
      NOOP
    } = require_constants();
    var {
      EventTarget: { addEventListener, removeEventListener }
    } = require_event_target();
    var { format, parse } = require_extension();
    var { toBuffer } = require_buffer_util();
    var kAborted = /* @__PURE__ */ Symbol("kAborted");
    var protocolVersions = [8, 13];
    var readyStates = ["CONNECTING", "OPEN", "CLOSING", "CLOSED"];
    var subprotocolRegex = /^[!#$%&'*+\-.0-9A-Z^_`|a-z~]+$/;
    var WebSocket2 = class _WebSocket extends EventEmitter {
      /**
       * Create a new `WebSocket`.
       *
       * @param {(String|URL)} address The URL to which to connect
       * @param {(String|String[])} [protocols] The subprotocols
       * @param {Object} [options] Connection options
       */
      constructor(address, protocols, options) {
        super();
        this._binaryType = BINARY_TYPES[0];
        this._closeCode = 1006;
        this._closeFrameReceived = false;
        this._closeFrameSent = false;
        this._closeMessage = EMPTY_BUFFER;
        this._closeTimer = null;
        this._errorEmitted = false;
        this._extensions = {};
        this._paused = false;
        this._protocol = "";
        this._readyState = _WebSocket.CONNECTING;
        this._receiver = null;
        this._sender = null;
        this._socket = null;
        if (address !== null) {
          this._bufferedAmount = 0;
          this._isServer = false;
          this._redirects = 0;
          if (protocols === void 0) {
            if (!options || options.protocols === void 0) {
              protocols = [];
            } else if (Array.isArray(options.protocols)) {
              protocols = options.protocols;
            } else {
              protocols = [options.protocols];
            }
          } else if (!Array.isArray(protocols)) {
            if (typeof protocols === "object" && protocols !== null) {
              options = protocols;
              if (options.protocols === void 0) {
                protocols = [];
              } else if (Array.isArray(options.protocols)) {
                protocols = options.protocols;
              } else {
                protocols = [options.protocols];
              }
            } else {
              protocols = [protocols];
            }
          }
          options = initAsClient(this, address, protocols, options);
        } else {
          this._isServer = true;
        }
        if (options.autoPong) {
          this._autoPong = true;
          this._autoPongComplete = () => autoPongComplete(this);
          this._pendingAutoPongs = 0;
          this._maxPendingAutoPongs = options.maxPendingAutoPongs | 0;
        }
        this._closeTimeout = options.closeTimeout;
      }
      /**
       * For historical reasons, the custom "nodebuffer" type is used by the default
       * instead of "blob".
       *
       * @type {String}
       */
      get binaryType() {
        return this._binaryType;
      }
      set binaryType(type) {
        if (!BINARY_TYPES.includes(type)) return;
        this._binaryType = type;
        if (this._receiver) this._receiver._binaryType = type;
      }
      /**
       * @type {Number}
       */
      get bufferedAmount() {
        if (!this._socket) return this._bufferedAmount;
        return this._socket._writableState.length + this._sender._bufferedBytes;
      }
      /**
       * @type {String}
       */
      get extensions() {
        return Object.keys(this._extensions).join();
      }
      /**
       * @type {Boolean}
       */
      get isPaused() {
        return this._paused;
      }
      /**
       * @type {Function}
       */
      /* istanbul ignore next */
      get onclose() {
        return null;
      }
      /**
       * @type {Function}
       */
      /* istanbul ignore next */
      get onerror() {
        return null;
      }
      /**
       * @type {Function}
       */
      /* istanbul ignore next */
      get onopen() {
        return null;
      }
      /**
       * @type {Function}
       */
      /* istanbul ignore next */
      get onmessage() {
        return null;
      }
      /**
       * @type {String}
       */
      get protocol() {
        return this._protocol;
      }
      /**
       * @type {Number}
       */
      get readyState() {
        return this._readyState;
      }
      /**
       * @type {String}
       */
      get url() {
        return this._url;
      }
      /**
       * Set up the socket and the internal resources.
       *
       * @param {Duplex} socket The network socket between the server and client
       * @param {Buffer} head The first packet of the upgraded stream
       * @param {Object} options Options object
       * @param {Boolean} [options.allowSynchronousEvents=false] Specifies whether
       *     any of the `'message'`, `'ping'`, and `'pong'` events can be emitted
       *     multiple times in the same tick
       * @param {Function} [options.generateMask] The function used to generate the
       *     masking key
       * @param {Number} [options.maxBufferedChunks=0] The maximum number of
       *     buffered data chunks
       * @param {Number} [options.maxFragments=0] The maximum number of message
       *     fragments
       * @param {Number} [options.maxPayload=0] The maximum allowed message size
       * @param {Boolean} [options.skipUTF8Validation=false] Specifies whether or
       *     not to skip UTF-8 validation for text and close messages
       * @private
       */
      setSocket(socket, head, options) {
        const receiver = new Receiver2({
          allowSynchronousEvents: options.allowSynchronousEvents,
          binaryType: this.binaryType,
          extensions: this._extensions,
          isServer: this._isServer,
          maxBufferedChunks: options.maxBufferedChunks,
          maxFragments: options.maxFragments,
          maxPayload: options.maxPayload,
          skipUTF8Validation: options.skipUTF8Validation
        });
        const sender = new Sender2(socket, this._extensions, options.generateMask);
        this._receiver = receiver;
        this._sender = sender;
        this._socket = socket;
        receiver[kWebSocket] = this;
        sender[kWebSocket] = this;
        socket[kWebSocket] = this;
        receiver.on("conclude", receiverOnConclude);
        receiver.on("drain", receiverOnDrain);
        receiver.on("error", receiverOnError);
        receiver.on("message", receiverOnMessage);
        receiver.on("ping", receiverOnPing);
        receiver.on("pong", receiverOnPong);
        sender.onerror = senderOnError;
        if (socket.setTimeout) socket.setTimeout(0);
        if (socket.setNoDelay) socket.setNoDelay();
        if (head.length > 0) socket.unshift(head);
        socket.on("close", socketOnClose);
        socket.on("data", socketOnData);
        socket.on("end", socketOnEnd);
        socket.on("error", socketOnError);
        this._readyState = _WebSocket.OPEN;
        this.emit("open");
      }
      /**
       * Emit the `'close'` event.
       *
       * @private
       */
      emitClose() {
        if (!this._socket) {
          this._readyState = _WebSocket.CLOSED;
          this.emit("close", this._closeCode, this._closeMessage);
          return;
        }
        if (this._extensions[PerMessageDeflate2.extensionName]) {
          this._extensions[PerMessageDeflate2.extensionName].cleanup();
        }
        this._receiver.removeAllListeners();
        this._readyState = _WebSocket.CLOSED;
        this.emit("close", this._closeCode, this._closeMessage);
      }
      /**
       * Start a closing handshake.
       *
       *          +----------+   +-----------+   +----------+
       *     - - -|ws.close()|-->|close frame|-->|ws.close()|- - -
       *    |     +----------+   +-----------+   +----------+     |
       *          +----------+   +-----------+         |
       * CLOSING  |ws.close()|<--|close frame|<--+-----+       CLOSING
       *          +----------+   +-----------+   |
       *    |           |                        |   +---+        |
       *                +------------------------+-->|fin| - - - -
       *    |         +---+                      |   +---+
       *     - - - - -|fin|<---------------------+
       *              +---+
       *
       * @param {Number} [code] Status code explaining why the connection is closing
       * @param {(String|Buffer)} [data] The reason why the connection is
       *     closing
       * @public
       */
      close(code, data) {
        if (this.readyState === _WebSocket.CLOSED) return;
        if (this.readyState === _WebSocket.CONNECTING) {
          const msg = "WebSocket was closed before the connection was established";
          abortHandshake(this, this._req, msg);
          return;
        }
        if (this.readyState === _WebSocket.CLOSING) {
          if (this._closeFrameSent && (this._closeFrameReceived || this._receiver._writableState.errorEmitted)) {
            this._socket.end();
          }
          return;
        }
        this._sender.close(code, data, !this._isServer, (err) => {
          if (err) return;
          this._closeFrameSent = true;
          if (this._closeFrameReceived || this._receiver._writableState.errorEmitted) {
            this._socket.end();
          }
        });
        this._readyState = _WebSocket.CLOSING;
        setCloseTimer(this);
      }
      /**
       * Pause the socket.
       *
       * @public
       */
      pause() {
        if (this.readyState === _WebSocket.CONNECTING || this.readyState === _WebSocket.CLOSED) {
          return;
        }
        this._paused = true;
        this._socket.pause();
      }
      /**
       * Send a ping.
       *
       * @param {*} [data] The data to send
       * @param {Boolean} [mask] Indicates whether or not to mask `data`
       * @param {Function} [cb] Callback which is executed when the ping is sent
       * @public
       */
      ping(data, mask, cb) {
        if (this.readyState === _WebSocket.CONNECTING) {
          throw new Error("WebSocket is not open: readyState 0 (CONNECTING)");
        }
        if (typeof data === "function") {
          cb = data;
          data = mask = void 0;
        } else if (typeof mask === "function") {
          cb = mask;
          mask = void 0;
        }
        if (typeof data === "number") data = data.toString();
        if (this.readyState !== _WebSocket.OPEN) {
          sendAfterClose(this, data, cb);
          return;
        }
        if (mask === void 0) mask = !this._isServer;
        this._sender.ping(data || EMPTY_BUFFER, mask, cb);
      }
      /**
       * Send a pong.
       *
       * @param {*} [data] The data to send
       * @param {Boolean} [mask] Indicates whether or not to mask `data`
       * @param {Function} [cb] Callback which is executed when the pong is sent
       * @public
       */
      pong(data, mask, cb) {
        if (this.readyState === _WebSocket.CONNECTING) {
          throw new Error("WebSocket is not open: readyState 0 (CONNECTING)");
        }
        if (typeof data === "function") {
          cb = data;
          data = mask = void 0;
        } else if (typeof mask === "function") {
          cb = mask;
          mask = void 0;
        }
        if (typeof data === "number") data = data.toString();
        if (this.readyState !== _WebSocket.OPEN) {
          sendAfterClose(this, data, cb);
          return;
        }
        if (mask === void 0) mask = !this._isServer;
        this._sender.pong(data || EMPTY_BUFFER, mask, cb);
      }
      /**
       * Resume the socket.
       *
       * @public
       */
      resume() {
        if (this.readyState === _WebSocket.CONNECTING || this.readyState === _WebSocket.CLOSED) {
          return;
        }
        this._paused = false;
        if (!this._receiver._writableState.needDrain) this._socket.resume();
      }
      /**
       * Send a data message.
       *
       * @param {*} data The message to send
       * @param {Object} [options] Options object
       * @param {Boolean} [options.binary] Specifies whether `data` is binary or
       *     text
       * @param {Boolean} [options.compress] Specifies whether or not to compress
       *     `data`
       * @param {Boolean} [options.fin=true] Specifies whether the fragment is the
       *     last one
       * @param {Boolean} [options.mask] Specifies whether or not to mask `data`
       * @param {Function} [cb] Callback which is executed when data is written out
       * @public
       */
      send(data, options, cb) {
        if (this.readyState === _WebSocket.CONNECTING) {
          throw new Error("WebSocket is not open: readyState 0 (CONNECTING)");
        }
        if (typeof options === "function") {
          cb = options;
          options = {};
        }
        if (typeof data === "number") data = data.toString();
        if (this.readyState !== _WebSocket.OPEN) {
          sendAfterClose(this, data, cb);
          return;
        }
        const opts = {
          binary: typeof data !== "string",
          mask: !this._isServer,
          compress: true,
          fin: true,
          ...options
        };
        if (!this._extensions[PerMessageDeflate2.extensionName]) {
          opts.compress = false;
        }
        this._sender.send(data || EMPTY_BUFFER, opts, cb);
      }
      /**
       * Forcibly close the connection.
       *
       * @public
       */
      terminate() {
        if (this.readyState === _WebSocket.CLOSED) return;
        if (this.readyState === _WebSocket.CONNECTING) {
          const msg = "WebSocket was closed before the connection was established";
          abortHandshake(this, this._req, msg);
          return;
        }
        if (this._socket) {
          this._readyState = _WebSocket.CLOSING;
          this._socket.destroy();
        }
      }
    };
    Object.defineProperty(WebSocket2, "CONNECTING", {
      enumerable: true,
      value: readyStates.indexOf("CONNECTING")
    });
    Object.defineProperty(WebSocket2.prototype, "CONNECTING", {
      enumerable: true,
      value: readyStates.indexOf("CONNECTING")
    });
    Object.defineProperty(WebSocket2, "OPEN", {
      enumerable: true,
      value: readyStates.indexOf("OPEN")
    });
    Object.defineProperty(WebSocket2.prototype, "OPEN", {
      enumerable: true,
      value: readyStates.indexOf("OPEN")
    });
    Object.defineProperty(WebSocket2, "CLOSING", {
      enumerable: true,
      value: readyStates.indexOf("CLOSING")
    });
    Object.defineProperty(WebSocket2.prototype, "CLOSING", {
      enumerable: true,
      value: readyStates.indexOf("CLOSING")
    });
    Object.defineProperty(WebSocket2, "CLOSED", {
      enumerable: true,
      value: readyStates.indexOf("CLOSED")
    });
    Object.defineProperty(WebSocket2.prototype, "CLOSED", {
      enumerable: true,
      value: readyStates.indexOf("CLOSED")
    });
    [
      "binaryType",
      "bufferedAmount",
      "extensions",
      "isPaused",
      "protocol",
      "readyState",
      "url"
    ].forEach((property) => {
      Object.defineProperty(WebSocket2.prototype, property, { enumerable: true });
    });
    ["open", "error", "close", "message"].forEach((method) => {
      Object.defineProperty(WebSocket2.prototype, `on${method}`, {
        enumerable: true,
        get() {
          for (const listener of this.listeners(method)) {
            if (listener[kForOnEventAttribute]) return listener[kListener];
          }
          return null;
        },
        set(handler) {
          for (const listener of this.listeners(method)) {
            if (listener[kForOnEventAttribute]) {
              this.removeListener(method, listener);
              break;
            }
          }
          if (typeof handler !== "function") return;
          this.addEventListener(method, handler, {
            [kForOnEventAttribute]: true
          });
        }
      });
    });
    WebSocket2.prototype.addEventListener = addEventListener;
    WebSocket2.prototype.removeEventListener = removeEventListener;
    module.exports = WebSocket2;
    function initAsClient(websocket, address, protocols, options) {
      const opts = {
        allowSynchronousEvents: true,
        autoPong: true,
        closeTimeout: CLOSE_TIMEOUT,
        protocolVersion: protocolVersions[1],
        maxBufferedChunks: 256 * 1024,
        maxFragments: 16 * 1024,
        maxPayload: 100 * 1024 * 1024,
        maxPendingAutoPongs: 60,
        skipUTF8Validation: false,
        perMessageDeflate: true,
        followRedirects: false,
        maxRedirects: 10,
        ...options,
        socketPath: void 0,
        hostname: void 0,
        protocol: void 0,
        protocols: void 0,
        timeout: void 0,
        method: "GET",
        host: void 0,
        path: void 0,
        port: void 0
      };
      if (!protocolVersions.includes(opts.protocolVersion)) {
        throw new RangeError(
          `Unsupported protocol version: ${opts.protocolVersion} (supported versions: ${protocolVersions.join(", ")})`
        );
      }
      let parsedUrl;
      if (address instanceof URL2) {
        parsedUrl = address;
      } else {
        try {
          parsedUrl = new URL2(address);
        } catch {
          throw new SyntaxError(`Invalid URL: ${address}`);
        }
      }
      if (parsedUrl.protocol === "http:" || parsedUrl.protocol === "https:") {
        parsedUrl = new URL2(parsedUrl);
        parsedUrl.protocol = parsedUrl.protocol === "http:" ? "ws:" : "wss:";
      }
      websocket._url = parsedUrl.href;
      const isSecure = parsedUrl.protocol === "wss:";
      const isIpcUrl = parsedUrl.protocol === "ws+unix:";
      let invalidUrlMessage;
      if (parsedUrl.protocol !== "ws:" && !isSecure && !isIpcUrl) {
        invalidUrlMessage = `The URL's protocol must be one of "ws:", "wss:", "http:", "https:", or "ws+unix:"`;
      } else if (isIpcUrl && !parsedUrl.pathname) {
        invalidUrlMessage = "The URL's pathname is empty";
      } else if (parsedUrl.hash) {
        invalidUrlMessage = "The URL contains a fragment identifier";
      }
      if (invalidUrlMessage) {
        const err = new SyntaxError(invalidUrlMessage);
        if (websocket._redirects === 0) {
          throw err;
        } else {
          emitErrorAndClose(websocket, err);
          return;
        }
      }
      const defaultPort = isSecure ? 443 : 80;
      const key = randomBytes7(16).toString("base64");
      const request = isSecure ? https.request : http.request;
      const protocolSet = /* @__PURE__ */ new Set();
      let perMessageDeflate;
      opts.createConnection = opts.createConnection || (isSecure ? tlsConnect : netConnect);
      opts.defaultPort = opts.defaultPort || defaultPort;
      opts.port = parsedUrl.port || defaultPort;
      opts.host = parsedUrl.hostname.startsWith("[") ? parsedUrl.hostname.slice(1, -1) : parsedUrl.hostname;
      opts.headers = {
        ...opts.headers,
        "Sec-WebSocket-Version": opts.protocolVersion,
        "Sec-WebSocket-Key": key,
        Connection: "Upgrade",
        Upgrade: "websocket"
      };
      opts.path = parsedUrl.pathname + parsedUrl.search;
      opts.timeout = opts.handshakeTimeout;
      if (opts.perMessageDeflate) {
        perMessageDeflate = new PerMessageDeflate2({
          ...opts.perMessageDeflate,
          isServer: false,
          maxPayload: opts.maxPayload
        });
        opts.headers["Sec-WebSocket-Extensions"] = format({
          [PerMessageDeflate2.extensionName]: perMessageDeflate.offer()
        });
      }
      if (protocols.length) {
        for (const protocol of protocols) {
          if (typeof protocol !== "string" || !subprotocolRegex.test(protocol) || protocolSet.has(protocol)) {
            throw new SyntaxError(
              "An invalid or duplicated subprotocol was specified"
            );
          }
          protocolSet.add(protocol);
        }
        opts.headers["Sec-WebSocket-Protocol"] = protocols.join(",");
      }
      if (opts.origin) {
        if (opts.protocolVersion < 13) {
          opts.headers["Sec-WebSocket-Origin"] = opts.origin;
        } else {
          opts.headers.Origin = opts.origin;
        }
      }
      if (parsedUrl.username || parsedUrl.password) {
        const username = querystring.unescape(parsedUrl.username);
        const password = querystring.unescape(parsedUrl.password);
        opts.auth = `${username}:${password}`;
      }
      if (isIpcUrl) {
        const i = opts.path.indexOf(":");
        if (i === -1) {
          opts.socketPath = opts.path;
          opts.path = "";
        } else {
          opts.socketPath = opts.path.slice(0, i);
          opts.path = opts.path.slice(i + 1);
        }
      }
      let req;
      if (opts.followRedirects) {
        if (websocket._redirects === 0) {
          websocket._originalIpc = isIpcUrl;
          websocket._originalSecure = isSecure;
          websocket._originalHostOrSocketPath = isIpcUrl ? opts.socketPath : parsedUrl.host;
          const headers = options && options.headers;
          options = { ...options, headers: {} };
          if (headers) {
            for (const [key2, value] of Object.entries(headers)) {
              options.headers[key2.toLowerCase()] = value;
            }
          }
        } else if (websocket.listenerCount("redirect") === 0) {
          const isSameHost = isIpcUrl ? websocket._originalIpc ? opts.socketPath === websocket._originalHostOrSocketPath : false : websocket._originalIpc ? false : parsedUrl.host === websocket._originalHostOrSocketPath;
          if (!isSameHost || websocket._originalSecure && !isSecure) {
            delete opts.headers.authorization;
            delete opts.headers.cookie;
            if (!isSameHost) delete opts.headers.host;
            opts.auth = void 0;
          }
        }
        if (opts.auth && !options.headers.authorization) {
          options.headers.authorization = "Basic " + Buffer.from(opts.auth).toString("base64");
        }
        try {
          req = websocket._req = request(opts);
        } catch (err) {
          if (websocket._redirects === 0) throw err;
          emitErrorAndClose(websocket, err);
          return;
        }
        if (websocket._redirects) {
          websocket.emit("redirect", websocket.url, req);
        }
      } else {
        req = websocket._req = request(opts);
      }
      if (opts.timeout) {
        req.on("timeout", () => {
          abortHandshake(websocket, req, "Opening handshake has timed out");
        });
      }
      req.on("error", (err) => {
        if (req === null || req[kAborted]) return;
        req = websocket._req = null;
        emitErrorAndClose(websocket, err);
      });
      req.on("response", (res) => {
        const location = res.headers.location;
        const statusCode = res.statusCode;
        if (location && opts.followRedirects && statusCode >= 300 && statusCode < 400) {
          if (++websocket._redirects > opts.maxRedirects) {
            abortHandshake(websocket, req, "Maximum redirects exceeded");
            return;
          }
          req.abort();
          let addr;
          try {
            addr = new URL2(location, address);
          } catch (e) {
            const err = new SyntaxError(`Invalid URL: ${location}`);
            emitErrorAndClose(websocket, err);
            return;
          }
          initAsClient(websocket, addr, protocols, options);
        } else if (!websocket.emit("unexpected-response", req, res)) {
          abortHandshake(
            websocket,
            req,
            `Unexpected server response: ${res.statusCode}`
          );
        }
      });
      req.on("upgrade", (res, socket, head) => {
        websocket.emit("upgrade", res);
        if (websocket.readyState !== WebSocket2.CONNECTING) return;
        req = websocket._req = null;
        const upgrade = res.headers.upgrade;
        if (upgrade === void 0 || upgrade.toLowerCase() !== "websocket") {
          abortHandshake(websocket, socket, "Invalid Upgrade header");
          return;
        }
        const digest = createHash4("sha1").update(key + GUID).digest("base64");
        if (res.headers["sec-websocket-accept"] !== digest) {
          abortHandshake(websocket, socket, "Invalid Sec-WebSocket-Accept header");
          return;
        }
        const serverProt = res.headers["sec-websocket-protocol"];
        let protError;
        if (serverProt !== void 0) {
          if (!protocolSet.size) {
            protError = "Server sent a subprotocol but none was requested";
          } else if (!protocolSet.has(serverProt)) {
            protError = "Server sent an invalid subprotocol";
          }
        } else if (protocolSet.size) {
          protError = "Server sent no subprotocol";
        }
        if (protError) {
          abortHandshake(websocket, socket, protError);
          return;
        }
        if (serverProt) websocket._protocol = serverProt;
        const secWebSocketExtensions = res.headers["sec-websocket-extensions"];
        if (secWebSocketExtensions !== void 0) {
          if (!perMessageDeflate) {
            const message = "Server sent a Sec-WebSocket-Extensions header but no extension was requested";
            abortHandshake(websocket, socket, message);
            return;
          }
          let extensions;
          try {
            extensions = parse(secWebSocketExtensions);
          } catch (err) {
            const message = "Invalid Sec-WebSocket-Extensions header";
            abortHandshake(websocket, socket, message);
            return;
          }
          const extensionNames = Object.keys(extensions);
          if (extensionNames.length !== 1 || extensionNames[0] !== PerMessageDeflate2.extensionName) {
            const message = "Server indicated an extension that was not requested";
            abortHandshake(websocket, socket, message);
            return;
          }
          try {
            perMessageDeflate.accept(extensions[PerMessageDeflate2.extensionName]);
          } catch (err) {
            const message = "Invalid Sec-WebSocket-Extensions header";
            abortHandshake(websocket, socket, message);
            return;
          }
          websocket._extensions[PerMessageDeflate2.extensionName] = perMessageDeflate;
        }
        websocket.setSocket(socket, head, {
          allowSynchronousEvents: opts.allowSynchronousEvents,
          generateMask: opts.generateMask,
          maxBufferedChunks: opts.maxBufferedChunks,
          maxFragments: opts.maxFragments,
          maxPayload: opts.maxPayload,
          skipUTF8Validation: opts.skipUTF8Validation
        });
      });
      if (opts.finishRequest) {
        opts.finishRequest(req, websocket);
      } else {
        req.end();
      }
      return opts;
    }
    function emitErrorAndClose(websocket, err) {
      websocket._readyState = WebSocket2.CLOSING;
      websocket._errorEmitted = true;
      websocket.emit("error", err);
      websocket.emitClose();
    }
    function netConnect(options) {
      options.path = options.socketPath;
      return net.connect(options);
    }
    function tlsConnect(options) {
      options.path = void 0;
      if (!options.servername && options.servername !== "") {
        options.servername = net.isIP(options.host) ? "" : options.host;
      }
      return tls.connect(options);
    }
    function abortHandshake(websocket, stream, message) {
      websocket._readyState = WebSocket2.CLOSING;
      const err = new Error(message);
      Error.captureStackTrace(err, abortHandshake);
      if (stream.setHeader) {
        stream[kAborted] = true;
        stream.abort();
        if (stream.socket && !stream.socket.destroyed) {
          stream.socket.destroy();
        }
        process.nextTick(emitErrorAndClose, websocket, err);
      } else {
        stream.destroy(err);
        stream.once("error", websocket.emit.bind(websocket, "error"));
        stream.once("close", websocket.emitClose.bind(websocket));
      }
    }
    function sendAfterClose(websocket, data, cb) {
      if (data) {
        const length = isBlob(data) ? data.size : toBuffer(data).length;
        if (websocket._socket) websocket._sender._bufferedBytes += length;
        else websocket._bufferedAmount += length;
      }
      if (cb) {
        const err = new Error(
          `WebSocket is not open: readyState ${websocket.readyState} (${readyStates[websocket.readyState]})`
        );
        process.nextTick(cb, err);
      }
    }
    function receiverOnConclude(code, reason) {
      const websocket = this[kWebSocket];
      websocket._closeFrameReceived = true;
      websocket._closeCode = code;
      if (reason.length === 0) {
        websocket._closeMessage = EMPTY_BUFFER;
      } else {
        websocket._closeMessage = Buffer.allocUnsafeSlow(reason.length);
        websocket._closeMessage.set(reason);
      }
      if (websocket._socket[kWebSocket] === void 0) return;
      websocket._socket.removeListener("data", socketOnData);
      process.nextTick(resume, websocket._socket);
      if (code === 1005) websocket.close();
      else websocket.close(code, reason);
    }
    function receiverOnDrain() {
      const websocket = this[kWebSocket];
      if (!websocket.isPaused) websocket._socket.resume();
    }
    function receiverOnError(err) {
      const websocket = this[kWebSocket];
      if (websocket._socket[kWebSocket] !== void 0) {
        websocket._socket.removeListener("data", socketOnData);
        process.nextTick(resume, websocket._socket);
        websocket.close(err[kStatusCode]);
      }
      if (!websocket._errorEmitted) {
        websocket._errorEmitted = true;
        websocket.emit("error", err);
      }
    }
    function receiverOnFinish() {
      this[kWebSocket].emitClose();
    }
    function receiverOnMessage(data, isBinary) {
      this[kWebSocket].emit("message", data, isBinary);
    }
    function receiverOnPing(data) {
      const websocket = this[kWebSocket];
      if (websocket._autoPong && websocket.readyState === WebSocket2.OPEN) {
        if (websocket._maxPendingAutoPongs > 0 && websocket._pendingAutoPongs >= websocket._maxPendingAutoPongs) {
          websocket.terminate();
        } else {
          websocket._pendingAutoPongs++;
          websocket.pong(data, !this._isServer, websocket._autoPongComplete);
        }
      }
      websocket.emit("ping", data);
    }
    function autoPongComplete(websocket) {
      websocket._pendingAutoPongs--;
    }
    function receiverOnPong(data) {
      this[kWebSocket].emit("pong", data);
    }
    function resume(stream) {
      stream.resume();
    }
    function senderOnError(err) {
      const websocket = this[kWebSocket];
      if (websocket.readyState === WebSocket2.CLOSED) return;
      if (websocket.readyState === WebSocket2.OPEN) {
        websocket._readyState = WebSocket2.CLOSING;
        setCloseTimer(websocket);
      }
      this._socket.end();
      if (!websocket._errorEmitted) {
        websocket._errorEmitted = true;
        websocket.emit("error", err);
      }
    }
    function setCloseTimer(websocket) {
      websocket._closeTimer = setTimeout(
        websocket._socket.destroy.bind(websocket._socket),
        websocket._closeTimeout
      );
    }
    function socketOnClose() {
      const websocket = this[kWebSocket];
      this.removeListener("close", socketOnClose);
      this.removeListener("data", socketOnData);
      this.removeListener("end", socketOnEnd);
      websocket._readyState = WebSocket2.CLOSING;
      if (!this._readableState.endEmitted && !websocket._closeFrameReceived && !websocket._receiver._writableState.errorEmitted && this._readableState.length !== 0) {
        const chunk = this.read(this._readableState.length);
        websocket._receiver.write(chunk);
      }
      websocket._receiver.end();
      this[kWebSocket] = void 0;
      clearTimeout(websocket._closeTimer);
      if (websocket._receiver._writableState.finished || websocket._receiver._writableState.errorEmitted) {
        websocket.emitClose();
      } else {
        websocket._receiver.on("error", receiverOnFinish);
        websocket._receiver.on("finish", receiverOnFinish);
      }
    }
    function socketOnData(chunk) {
      if (!this[kWebSocket]._receiver.write(chunk)) {
        this.pause();
      }
    }
    function socketOnEnd() {
      const websocket = this[kWebSocket];
      websocket._readyState = WebSocket2.CLOSING;
      websocket._receiver.end();
      this.end();
    }
    function socketOnError() {
      const websocket = this[kWebSocket];
      this.removeListener("error", socketOnError);
      this.on("error", NOOP);
      if (websocket) {
        websocket._readyState = WebSocket2.CLOSING;
        this.destroy();
      }
    }
  }
});

// node_modules/ws/lib/stream.js
var require_stream = __commonJS({
  "node_modules/ws/lib/stream.js"(exports, module) {
    "use strict";
    var WebSocket2 = require_websocket();
    var { Duplex } = __require("stream");
    function emitClose(stream) {
      stream.emit("close");
    }
    function duplexOnEnd() {
      if (!this.destroyed && this._writableState.finished) {
        this.destroy();
      }
    }
    function duplexOnError(err) {
      this.removeListener("error", duplexOnError);
      this.destroy();
      if (this.listenerCount("error") === 0) {
        this.emit("error", err);
      }
    }
    function createWebSocketStream2(ws, options) {
      let terminateOnDestroy = true;
      const duplex = new Duplex({
        ...options,
        autoDestroy: false,
        emitClose: false,
        objectMode: false,
        writableObjectMode: false
      });
      ws.on("message", function message(msg, isBinary) {
        const data = !isBinary && duplex._readableState.objectMode ? msg.toString() : msg;
        if (!duplex.push(data)) ws.pause();
      });
      ws.once("error", function error(err) {
        if (duplex.destroyed) return;
        terminateOnDestroy = false;
        duplex.destroy(err);
      });
      ws.once("close", function close() {
        if (duplex.destroyed) return;
        duplex.push(null);
      });
      duplex._destroy = function(err, callback) {
        if (ws.readyState === ws.CLOSED) {
          callback(err);
          process.nextTick(emitClose, duplex);
          return;
        }
        let called = false;
        ws.once("error", function error(err2) {
          called = true;
          callback(err2);
        });
        ws.once("close", function close() {
          if (!called) callback(err);
          process.nextTick(emitClose, duplex);
        });
        if (terminateOnDestroy) ws.terminate();
      };
      duplex._final = function(callback) {
        if (ws.readyState === ws.CONNECTING) {
          ws.once("open", function open() {
            duplex._final(callback);
          });
          return;
        }
        if (ws._socket === null) return;
        if (ws._socket._writableState.finished) {
          callback();
          if (duplex._readableState.endEmitted) duplex.destroy();
        } else {
          ws._socket.once("finish", function finish() {
            callback();
          });
          ws.close();
        }
      };
      duplex._read = function() {
        if (ws.isPaused) ws.resume();
      };
      duplex._write = function(chunk, encoding, callback) {
        if (ws.readyState === ws.CONNECTING) {
          ws.once("open", function open() {
            duplex._write(chunk, encoding, callback);
          });
          return;
        }
        ws.send(chunk, callback);
      };
      duplex.on("end", duplexOnEnd);
      duplex.on("error", duplexOnError);
      return duplex;
    }
    module.exports = createWebSocketStream2;
  }
});

// node_modules/ws/lib/subprotocol.js
var require_subprotocol = __commonJS({
  "node_modules/ws/lib/subprotocol.js"(exports, module) {
    "use strict";
    var { tokenChars } = require_validation();
    function parse(header) {
      const protocols = /* @__PURE__ */ new Set();
      let start = -1;
      let end = -1;
      let i = 0;
      for (i; i < header.length; i++) {
        const code = header.charCodeAt(i);
        if (end === -1 && tokenChars[code] === 1) {
          if (start === -1) start = i;
        } else if (i !== 0 && (code === 32 || code === 9)) {
          if (end === -1 && start !== -1) end = i;
        } else if (code === 44) {
          if (start === -1) {
            throw new SyntaxError(`Unexpected character at index ${i}`);
          }
          if (end === -1) end = i;
          const protocol2 = header.slice(start, end);
          if (protocols.has(protocol2)) {
            throw new SyntaxError(`The "${protocol2}" subprotocol is duplicated`);
          }
          protocols.add(protocol2);
          start = end = -1;
        } else {
          throw new SyntaxError(`Unexpected character at index ${i}`);
        }
      }
      if (start === -1 || end !== -1) {
        throw new SyntaxError("Unexpected end of input");
      }
      const protocol = header.slice(start, i);
      if (protocols.has(protocol)) {
        throw new SyntaxError(`The "${protocol}" subprotocol is duplicated`);
      }
      protocols.add(protocol);
      return protocols;
    }
    module.exports = { parse };
  }
});

// node_modules/ws/lib/websocket-server.js
var require_websocket_server = __commonJS({
  "node_modules/ws/lib/websocket-server.js"(exports, module) {
    "use strict";
    var EventEmitter = __require("events");
    var http = __require("http");
    var { Duplex } = __require("stream");
    var { createHash: createHash4 } = __require("crypto");
    var extension2 = require_extension();
    var PerMessageDeflate2 = require_permessage_deflate();
    var subprotocol2 = require_subprotocol();
    var WebSocket2 = require_websocket();
    var { CLOSE_TIMEOUT, GUID, kWebSocket } = require_constants();
    var keyRegex = /^[+/0-9A-Za-z]{22}==$/;
    var RUNNING = 0;
    var CLOSING = 1;
    var CLOSED = 2;
    var WebSocketServer2 = class extends EventEmitter {
      /**
       * Create a `WebSocketServer` instance.
       *
       * @param {Object} options Configuration options
       * @param {Boolean} [options.allowSynchronousEvents=true] Specifies whether
       *     any of the `'message'`, `'ping'`, and `'pong'` events can be emitted
       *     multiple times in the same tick
       * @param {Boolean} [options.autoPong=true] Specifies whether or not to
       *     automatically send a pong in response to a ping
       * @param {Number} [options.backlog=511] The maximum length of the queue of
       *     pending connections
       * @param {Boolean} [options.clientTracking=true] Specifies whether or not to
       *     track clients
       * @param {Number} [options.closeTimeout=30000] Duration in milliseconds to
       *     wait for the closing handshake to finish after `websocket.close()` is
       *     called
       * @param {Function} [options.handleProtocols] A hook to handle protocols
       * @param {String} [options.host] The hostname where to bind the server
       * @param {Number} [options.maxBufferedChunks=262144] The maximum number of
       *     buffered data chunks
       * @param {Number} [options.maxFragments=16384] The maximum number of message
       *     fragments
       * @param {Number} [options.maxPayload=104857600] The maximum allowed message
       *     size
       * @param {Number} [options.maxPendingAutoPongs=60] The maximum number of
       *     pending automatic pongs
       * @param {Boolean} [options.noServer=false] Enable no server mode
       * @param {String} [options.path] Accept only connections matching this path
       * @param {(Boolean|Object)} [options.perMessageDeflate=false] Enable/disable
       *     permessage-deflate
       * @param {Number} [options.port] The port where to bind the server
       * @param {(http.Server|https.Server)} [options.server] A pre-created HTTP/S
       *     server to use
       * @param {Boolean} [options.skipUTF8Validation=false] Specifies whether or
       *     not to skip UTF-8 validation for text and close messages
       * @param {Function} [options.verifyClient] A hook to reject connections
       * @param {Function} [options.WebSocket=WebSocket] Specifies the `WebSocket`
       *     class to use. It must be the `WebSocket` class or class that extends it
       * @param {Function} [callback] A listener for the `listening` event
       */
      constructor(options, callback) {
        super();
        options = {
          allowSynchronousEvents: true,
          autoPong: true,
          maxBufferedChunks: 256 * 1024,
          maxFragments: 16 * 1024,
          maxPayload: 100 * 1024 * 1024,
          maxPendingAutoPongs: 60,
          skipUTF8Validation: false,
          perMessageDeflate: false,
          handleProtocols: null,
          clientTracking: true,
          closeTimeout: CLOSE_TIMEOUT,
          verifyClient: null,
          noServer: false,
          backlog: null,
          // use default (511 as implemented in net.js)
          server: null,
          host: null,
          path: null,
          port: null,
          WebSocket: WebSocket2,
          ...options
        };
        if (options.port == null && !options.server && !options.noServer || options.port != null && (options.server || options.noServer) || options.server && options.noServer) {
          throw new TypeError(
            'One and only one of the "port", "server", or "noServer" options must be specified'
          );
        }
        if (options.port != null) {
          this._server = http.createServer((req, res) => {
            const body = http.STATUS_CODES[426];
            res.writeHead(426, {
              "Content-Length": body.length,
              "Content-Type": "text/plain"
            });
            res.end(body);
          });
          this._server.listen(
            options.port,
            options.host,
            options.backlog,
            callback
          );
        } else if (options.server) {
          this._server = options.server;
        }
        if (this._server) {
          const emitConnection = this.emit.bind(this, "connection");
          this._removeListeners = addListeners(this._server, {
            listening: this.emit.bind(this, "listening"),
            error: this.emit.bind(this, "error"),
            upgrade: (req, socket, head) => {
              this.handleUpgrade(req, socket, head, emitConnection);
            }
          });
        }
        if (options.perMessageDeflate === true) options.perMessageDeflate = {};
        if (options.clientTracking) {
          this.clients = /* @__PURE__ */ new Set();
          this._shouldEmitClose = false;
        }
        this.options = options;
        this._state = RUNNING;
      }
      /**
       * Returns the bound address, the address family name, and port of the server
       * as reported by the operating system if listening on an IP socket.
       * If the server is listening on a pipe or UNIX domain socket, the name is
       * returned as a string.
       *
       * @return {(Object|String|null)} The address of the server
       * @public
       */
      address() {
        if (this.options.noServer) {
          throw new Error('The server is operating in "noServer" mode');
        }
        if (!this._server) return null;
        return this._server.address();
      }
      /**
       * Stop the server from accepting new connections and emit the `'close'` event
       * when all existing connections are closed.
       *
       * @param {Function} [cb] A one-time listener for the `'close'` event
       * @public
       */
      close(cb) {
        if (this._state === CLOSED) {
          if (cb) {
            this.once("close", () => {
              cb(new Error("The server is not running"));
            });
          }
          process.nextTick(emitClose, this);
          return;
        }
        if (cb) this.once("close", cb);
        if (this._state === CLOSING) return;
        this._state = CLOSING;
        if (this.options.noServer || this.options.server) {
          if (this._server) {
            this._removeListeners();
            this._removeListeners = this._server = null;
          }
          if (this.clients) {
            if (!this.clients.size) {
              process.nextTick(emitClose, this);
            } else {
              this._shouldEmitClose = true;
            }
          } else {
            process.nextTick(emitClose, this);
          }
        } else {
          const server = this._server;
          this._removeListeners();
          this._removeListeners = this._server = null;
          server.close(() => {
            emitClose(this);
          });
        }
      }
      /**
       * See if a given request should be handled by this server instance.
       *
       * @param {http.IncomingMessage} req Request object to inspect
       * @return {Boolean} `true` if the request is valid, else `false`
       * @public
       */
      shouldHandle(req) {
        if (this.options.path) {
          const index = req.url.indexOf("?");
          const pathname = index !== -1 ? req.url.slice(0, index) : req.url;
          if (pathname !== this.options.path) return false;
        }
        return true;
      }
      /**
       * Handle a HTTP Upgrade request.
       *
       * @param {http.IncomingMessage} req The request object
       * @param {Duplex} socket The network socket between the server and client
       * @param {Buffer} head The first packet of the upgraded stream
       * @param {Function} cb Callback
       * @public
       */
      handleUpgrade(req, socket, head, cb) {
        socket.on("error", socketOnError);
        const key = req.headers["sec-websocket-key"];
        const upgrade = req.headers.upgrade;
        const version = req.headers["sec-websocket-version"];
        if (req.method !== "GET") {
          const message = "Invalid HTTP method";
          abortHandshakeOrEmitwsClientError(this, req, socket, 405, message);
          return;
        }
        if (upgrade === void 0 || upgrade.toLowerCase() !== "websocket") {
          const message = "Invalid Upgrade header";
          abortHandshakeOrEmitwsClientError(this, req, socket, 400, message);
          return;
        }
        if (key === void 0 || !keyRegex.test(key)) {
          const message = "Missing or invalid Sec-WebSocket-Key header";
          abortHandshakeOrEmitwsClientError(this, req, socket, 400, message);
          return;
        }
        if (version !== "13" && version !== "8") {
          const message = "Missing or invalid Sec-WebSocket-Version header";
          abortHandshakeOrEmitwsClientError(this, req, socket, 400, message, {
            "Sec-WebSocket-Version": "13, 8"
          });
          return;
        }
        if (!this.shouldHandle(req)) {
          abortHandshake(socket, 400);
          return;
        }
        const secWebSocketProtocol = req.headers["sec-websocket-protocol"];
        let protocols = /* @__PURE__ */ new Set();
        if (secWebSocketProtocol !== void 0) {
          try {
            protocols = subprotocol2.parse(secWebSocketProtocol);
          } catch (err) {
            const message = "Invalid Sec-WebSocket-Protocol header";
            abortHandshakeOrEmitwsClientError(this, req, socket, 400, message);
            return;
          }
        }
        const secWebSocketExtensions = req.headers["sec-websocket-extensions"];
        const extensions = {};
        if (this.options.perMessageDeflate && secWebSocketExtensions !== void 0) {
          const perMessageDeflate = new PerMessageDeflate2({
            ...this.options.perMessageDeflate,
            isServer: true,
            maxPayload: this.options.maxPayload
          });
          try {
            const offers = extension2.parse(secWebSocketExtensions);
            if (offers[PerMessageDeflate2.extensionName]) {
              perMessageDeflate.accept(offers[PerMessageDeflate2.extensionName]);
              extensions[PerMessageDeflate2.extensionName] = perMessageDeflate;
            }
          } catch (err) {
            const message = "Invalid or unacceptable Sec-WebSocket-Extensions header";
            abortHandshakeOrEmitwsClientError(this, req, socket, 400, message);
            return;
          }
        }
        if (this.options.verifyClient) {
          const info = {
            origin: req.headers[`${version === "8" ? "sec-websocket-origin" : "origin"}`],
            secure: !!(req.socket.authorized || req.socket.encrypted),
            req
          };
          if (this.options.verifyClient.length === 2) {
            this.options.verifyClient(info, (verified, code, message, headers) => {
              if (!verified) {
                return abortHandshake(socket, code || 401, message, headers);
              }
              this.completeUpgrade(
                extensions,
                key,
                protocols,
                req,
                socket,
                head,
                cb
              );
            });
            return;
          }
          if (!this.options.verifyClient(info)) return abortHandshake(socket, 401);
        }
        this.completeUpgrade(extensions, key, protocols, req, socket, head, cb);
      }
      /**
       * Upgrade the connection to WebSocket.
       *
       * @param {Object} extensions The accepted extensions
       * @param {String} key The value of the `Sec-WebSocket-Key` header
       * @param {Set} protocols The subprotocols
       * @param {http.IncomingMessage} req The request object
       * @param {Duplex} socket The network socket between the server and client
       * @param {Buffer} head The first packet of the upgraded stream
       * @param {Function} cb Callback
       * @throws {Error} If called more than once with the same socket
       * @private
       */
      completeUpgrade(extensions, key, protocols, req, socket, head, cb) {
        if (!socket.readable || !socket.writable) return socket.destroy();
        if (socket[kWebSocket]) {
          throw new Error(
            "server.handleUpgrade() was called more than once with the same socket, possibly due to a misconfiguration"
          );
        }
        if (this._state > RUNNING) return abortHandshake(socket, 503);
        const digest = createHash4("sha1").update(key + GUID).digest("base64");
        const headers = [
          "HTTP/1.1 101 Switching Protocols",
          "Upgrade: websocket",
          "Connection: Upgrade",
          `Sec-WebSocket-Accept: ${digest}`
        ];
        const ws = new this.options.WebSocket(null, void 0, this.options);
        if (protocols.size) {
          const protocol = this.options.handleProtocols ? this.options.handleProtocols(protocols, req) : protocols.values().next().value;
          if (protocol) {
            headers.push(`Sec-WebSocket-Protocol: ${protocol}`);
            ws._protocol = protocol;
          }
        }
        if (extensions[PerMessageDeflate2.extensionName]) {
          const params = extensions[PerMessageDeflate2.extensionName].params;
          const value = extension2.format({
            [PerMessageDeflate2.extensionName]: [params]
          });
          headers.push(`Sec-WebSocket-Extensions: ${value}`);
          ws._extensions = extensions;
        }
        this.emit("headers", headers, req);
        socket.write(headers.concat("\r\n").join("\r\n"));
        socket.removeListener("error", socketOnError);
        ws.setSocket(socket, head, {
          allowSynchronousEvents: this.options.allowSynchronousEvents,
          maxBufferedChunks: this.options.maxBufferedChunks,
          maxFragments: this.options.maxFragments,
          maxPayload: this.options.maxPayload,
          skipUTF8Validation: this.options.skipUTF8Validation
        });
        if (this.clients) {
          this.clients.add(ws);
          ws.on("close", () => {
            this.clients.delete(ws);
            if (this._shouldEmitClose && !this.clients.size) {
              process.nextTick(emitClose, this);
            }
          });
        }
        cb(ws, req);
      }
    };
    module.exports = WebSocketServer2;
    function addListeners(server, map) {
      for (const event of Object.keys(map)) server.on(event, map[event]);
      return function removeListeners() {
        for (const event of Object.keys(map)) {
          server.removeListener(event, map[event]);
        }
      };
    }
    function emitClose(server) {
      server._state = CLOSED;
      server.emit("close");
    }
    function socketOnError() {
      this.destroy();
    }
    function abortHandshake(socket, code, message, headers) {
      message = message || http.STATUS_CODES[code];
      headers = {
        Connection: "close",
        "Content-Type": "text/html",
        "Content-Length": Buffer.byteLength(message),
        ...headers
      };
      socket.once("finish", socket.destroy);
      socket.end(
        `HTTP/1.1 ${code} ${http.STATUS_CODES[code]}\r
` + Object.keys(headers).map((h) => `${h}: ${headers[h]}`).join("\r\n") + "\r\n\r\n" + message
      );
    }
    function abortHandshakeOrEmitwsClientError(server, req, socket, code, message, headers) {
      if (server.listenerCount("wsClientError")) {
        const err = new Error(message);
        Error.captureStackTrace(err, abortHandshakeOrEmitwsClientError);
        server.emit("wsClientError", err, socket, req);
      } else {
        abortHandshake(socket, code, message, headers);
      }
    }
  }
});

// selfhost/main.ts
import { readFileSync as readFileSync3 } from "node:fs";

// selfhost/admin.ts
import { unlinkSync as unlinkSync2 } from "node:fs";
import { connect, createServer } from "node:net";

// src/limits.ts
var MAX_DEVICES = 10;
var MAX_FRAME_BYTES = 256 * 1024;
var RATE_LIMITED_PARSE_CHARS = 4096;
var RATE_LIMITED_SCAN_CHARS = 512;
var RATE_PER_SEC = 20;
var RATE_BURST = 100;
var TOKEN_TTL_SECONDS = 30 * 24 * 60 * 60;
var MAX_NAME_CHARS = 64;
var MAX_PLATFORM_CHARS = 32;
var MAX_REF_CHARS = 64;
var STALE_MS = 75e3;
var MAX_PUSH_TOKEN_CHARS = 512;
var MAX_PUSH_TOKENS_PER_DEVICE = 3;
var NOTIFY_COALESCE_MS = 3e4;

// src/validate.ts
var UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
var CONTROL = /[\u0000-\u001f\u007f-\u009f\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/;
var CONTROL_ALL = new RegExp(CONTROL.source, "g");
var displayText = (s) => String(s ?? "").replace(CONTROL_ALL, (c) => `\\u{${(c.codePointAt(0) ?? 0).toString(16).toUpperCase().padStart(4, "0")}}`);
var isUuid = (v) => typeof v === "string" && UUID.test(v);
function isPublicKey(v) {
  if (typeof v !== "string" || v.length !== 44) return false;
  try {
    return btoa(atob(v)) === v && atob(v).length === 32;
  } catch {
    return false;
  }
}
var text = (v, max) => typeof v === "string" && v.trim().length > 0 && [...v].length <= max && !CONTROL.test(v);
function parseDevice(v) {
  if (typeof v !== "object" || v === null) return "device is required";
  const d = v;
  if (!isUuid(d.id)) return "device id must be a UUID";
  if (!text(d.name, MAX_NAME_CHARS)) return `device name must be 1-${MAX_NAME_CHARS} characters`;
  if (!text(d.platform, MAX_PLATFORM_CHARS)) return `platform must be 1-${MAX_PLATFORM_CHARS} characters`;
  if (!isPublicKey(d.publicKey)) return "publicKey must be a base64 32-byte key";
  return { id: d.id.toLowerCase(), name: d.name.trim(), platform: d.platform.trim(), publicKey: d.publicKey };
}

// selfhost/audit.ts
import { createHash } from "node:crypto";
var requestLabel = (requestId) => createHash("sha256").update(`request:${requestId}`).digest("hex").slice(0, 12);
var auditLine = (event, fields) => `audit ${JSON.stringify({ event, ...fields })}`;
var consoleAudit = (event, fields) => console.log(auditLine(event, fields));

// selfhost/pairing.ts
import { createHash as createHash2, createHmac, randomBytes, randomInt, timingSafeEqual } from "node:crypto";

// selfhost/config.ts
var SELFHOST_VERSION = "1.0.0";
var RELAY_KIND = "pandaos-relay";
var DEFAULT_LISTEN_HOST = "127.0.0.1";
var DEFAULT_PORT = 8790;
var STATE_FILE = "state.json";
var ADMIN_SOCKET_FILE = "admin.sock";
var SHARED_SOCKET_MODE = 432;
var ID_FILE_MODE = 416;
var SECRET_FILE_MODE = 416;
var PAIR_TTL_MS = 10 * 6e4;
var PAIR_CLAIM_GRACE_MS = 2 * 6e4;
var MAX_PENDING_PER_LISTENER = 20;
var MAX_PENDING_PER_CLIENT = 3;
var MAX_CODELESS_PER_KEY = 1;
var MAX_PENDING_PER_SUBNET = 6;
var MAX_CODE_FAILURES = 5;
var CODE_FAILURE_WINDOW_MS = PAIR_TTL_MS;
var MAX_SESSIONS_PER_REQUEST = 256;
var MAX_LIVE_CODES = 20;
var CODE_ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
var CODE_CHARS = 10;
var CODE_GROUP = 5;
var CONFIRM_CHARS = 6;
var CONFIRM_GROUP = 3;
var GRANT_OFFER_TTL_MS = 60 * 6e4;
var MAX_RECIPIENT_BUFFERED_BYTES = 16 * MAX_FRAME_BYTES;
var DEFAULT_RATE_LIMITS = {
  auth: { perIp: 10, global: 300, windowMs: 6e4 },
  poll: { perIp: 90, global: 900, windowMs: 6e4 },
  account: { perDevice: 120, perAccount: 1200, windowMs: 6e4 }
};
var SUBNET_48_FACTOR = 4;
var MAX_LIMITER_KEYS = 1e4;
var MAX_AUTH_BODY_BYTES = 16 * 1024;
var MAX_FORM_BODY_BYTES = 4 * 1024;
var REAP_INTERVAL_MS = 15e3;
var POLL_RETRY_SECONDS = 2;
var MAX_WS_PAYLOAD_BYTES = 1024 * 1024;
var HTTP_REQUEST_TIMEOUT_MS = 3e4;

// selfhost/limiter.ts
function createLimiter(limit, windowMs, now, maxKeys = MAX_LIMITER_KEYS) {
  let windows = /* @__PURE__ */ new Map();
  const prune = (t) => {
    windows = new Map([...windows].filter(([, w]) => w.resetAt > t));
  };
  return {
    hit(key) {
      const t = now();
      const current = windows.get(key);
      if (!current || current.resetAt <= t) {
        if (!current && windows.size >= maxKeys) prune(t);
        if (!current && windows.size >= maxKeys) return false;
        windows.set(key, { count: 1, resetAt: t + windowMs });
        return limit >= 1;
      }
      if (current.count >= limit) return false;
      windows.set(key, { count: current.count + 1, resetAt: current.resetAt });
      return true;
    }
  };
}
function subnet48Key(key) {
  const m = /^([a-z-]+):([0-9a-f]{1,4}:[0-9a-f]{1,4}:[0-9a-f]{1,4}):[0-9a-f]{1,4}::\/64$/.exec(key);
  return m ? `${m[1]}:${m[2]}::/48` : null;
}
function subnetKey(key) {
  const v4 = /^([a-z-]+):(\d{1,3}\.\d{1,3}\.\d{1,3})\.\d{1,3}$/.exec(key);
  return v4 ? `${v4[1]}:${v4[2]}.0/24` : subnet48Key(key) ?? key;
}
function createIpLimiter(spec, now) {
  const perSubnet = createLimiter(spec.perIp * SUBNET_48_FACTOR, spec.windowMs, now);
  const perIp = createLimiter(spec.perIp, spec.windowMs, now);
  const global = createLimiter(spec.global, spec.windowMs, now);
  return (ip) => {
    const subnet = subnet48Key(ip);
    return (subnet === null || perSubnet.hit(subnet)) && perIp.hit(ip) && global.hit("all");
  };
}
function createFailureCounter(max, windowMs, now, maxKeys = MAX_LIMITER_KEYS) {
  let windows = /* @__PURE__ */ new Map();
  const live = (key, t) => {
    const w = windows.get(key);
    return w && w.resetAt > t ? w : void 0;
  };
  return {
    blocked(key) {
      return (live(key, now())?.count ?? 0) >= max;
    },
    fail(key) {
      const t = now();
      const current = live(key, t);
      if (!current && windows.size >= maxKeys) windows = new Map([...windows].filter(([, w]) => w.resetAt > t));
      if (!current && windows.size >= maxKeys) return true;
      const count = (current?.count ?? 0) + 1;
      windows = new Map(windows).set(key, { count, resetAt: current?.resetAt ?? t + windowMs });
      return count >= max;
    }
  };
}
var createClientBudgets = (limits, now) => ({
  auth: createIpLimiter(limits.auth, now),
  poll: createIpLimiter(limits.poll, now),
  codeFailures: createFailureCounter(MAX_CODE_FAILURES, CODE_FAILURE_WINDOW_MS, now)
});

// selfhost/pairing.ts
var CHALLENGE = /^[A-Za-z0-9_-]{43}$/;
var VERIFIER = /^[A-Za-z0-9._~-]{43,128}$/;
var REQUEST_ID = /^[A-Za-z0-9_-]{43}$/;
var isChallenge = (v) => typeof v === "string" && CHALLENGE.test(v);
var isVerifier = (v) => typeof v === "string" && VERIFIER.test(v);
var isRequestId = (v) => typeof v === "string" && REQUEST_ID.test(v);
var challengeOf = (verifier) => createHash2("sha256").update(verifier).digest("base64url");
function normalizeCode(input) {
  const s = input.toUpperCase().replace(/[\s-]/g, "").replace(/O/g, "0").replace(/[IL]/g, "1");
  if (s.length !== CODE_CHARS) return null;
  return [...s].every((c) => CODE_ALPHABET.includes(c)) ? s : null;
}
function normalizeConfirmation(input) {
  const s = input.toUpperCase().replace(/[\s-]/g, "").replace(/O/g, "0").replace(/[IL]/g, "1");
  return s.length === CONFIRM_CHARS && [...s].every((c) => CODE_ALPHABET.includes(c)) ? s : null;
}
var groupCode = (code, group = CODE_GROUP) => code.match(new RegExp(`.{1,${group}}`, "g"))?.join("-") ?? code;
var groupConfirmation = (confirmation) => groupCode(confirmation, CONFIRM_GROUP);
function newCode(chars = CODE_CHARS) {
  let s = "";
  for (let i = 0; i < chars; i++) s += CODE_ALPHABET[randomInt(CODE_ALPHABET.length)];
  return s;
}
var liveUntil = (r) => r.status === "claimed" ? r.expiresAt + PAIR_CLAIM_GRACE_MS : r.expiresAt;
var DEFAULT_PENDING_LIMITS = {
  perListener: MAX_PENDING_PER_LISTENER,
  perClient: MAX_PENDING_PER_CLIENT,
  perSubnet: MAX_PENDING_PER_SUBNET
};
var poolOf = (r) => r.codeless ? `${r.via}+secret` : r.via;
var holdsSlot = (r) => r.status === "pending" || r.status === "approved";
var starterOf = (r) => r.codeless ? `key:${r.device.publicKey}` : subnetKey(r.client);
function evictionVictim(pool, starter) {
  const evictable = pool.filter((r) => r.status === "pending");
  const byNet = /* @__PURE__ */ new Map();
  for (const r of evictable) byNet.set(starterOf(r), [...byNet.get(starterOf(r)) ?? [], r]);
  const own = byNet.get(starter)?.length ?? 0;
  const oldest = (rs) => rs.reduce((a, b) => b.expiresAt < a.expiresAt ? b : a);
  const heaviest = [...byNet.values()].filter((rs) => rs.length > own).sort((a, b) => b.length - a.length || oldest(a).expiresAt - oldest(b).expiresAt)[0];
  return heaviest ? oldest(heaviest) : void 0;
}
function createPairing(secret, now, limits = DEFAULT_PENDING_LIMITS) {
  let codes = [];
  let requests = /* @__PURE__ */ new Map();
  const hashCode = (kind, normalized) => createHmac("sha256", secret).update(`code:${kind}:${normalized}`).digest();
  const prune = () => {
    const t = now();
    codes = codes.filter((c) => c.expiresAt > t);
    if ([...requests.values()].some((r) => liveUntil(r) <= t)) {
      requests = new Map([...requests].filter(([, r]) => liveUntil(r) > t));
    }
  };
  const store = (next) => {
    const updated = new Map(requests).set(next.id, next);
    if (holdsSlot(next) || next.status === "claimed") return updated;
    const closed = [...updated.values()].filter((r) => !holdsSlot(r) && r.status !== "claimed" && poolOf(r) === poolOf(next)).sort((a, b) => a.expiresAt - b.expiresAt);
    const excess = new Set(closed.slice(0, Math.max(0, closed.length - limits.perListener)).map((r) => r.id));
    return excess.size === 0 ? updated : new Map([...updated].filter(([k]) => !excess.has(k)));
  };
  return {
    mintCode(kind, request) {
      prune();
      const code = newCode();
      const entry = { kind, hash: hashCode(kind, code), expiresAt: now() + PAIR_TTL_MS, ...request === void 0 ? {} : { request } };
      const sameKind = codes.filter((c) => c.kind === kind);
      const dropped = sameKind.length >= MAX_LIVE_CODES ? new Set(sameKind.slice(0, sameKind.length - MAX_LIVE_CODES + 1)) : /* @__PURE__ */ new Set();
      codes = [...codes.filter((c) => !dropped.has(c)), entry];
      return { code: groupCode(code), expiresIn: Math.floor(PAIR_TTL_MS / 1e3) };
    },
    useCode(kind, input, opts = {}) {
      prune();
      const normalized = normalizeCode(input);
      const candidate = hashCode(kind, normalized ?? "");
      const allowUnbound = opts.allowUnbound ?? true;
      let match;
      let unboundHeld = false;
      for (const c of codes) {
        const equal = timingSafeEqual(c.hash, candidate) && c.kind === kind && normalized !== null;
        const usable = c.request === void 0 ? allowUnbound : c.request === opts.request;
        if (equal && usable && match === void 0) match = c;
        if (equal && !usable && c.request === void 0) unboundHeld = true;
      }
      if (!match) return unboundHeld ? "unbound" : "miss";
      codes = codes.filter((c) => c !== match);
      return match.request === void 0 && opts.request !== void 0 ? "ok-unbound" : "ok";
    },
    liveCodes(kind) {
      prune();
      return codes.filter((c) => c.kind === kind).length;
    },
    start(device, challenge, origin) {
      prune();
      const pool = poolOf(origin);
      const replaced = (r) => r.client === origin.client && r.device.id === device.id && poolOf(r) === pool;
      const kept = [...requests].filter(([, r]) => !replaced(r));
      const live = kept.map(([, r]) => r).filter(holdsSlot);
      if (origin.via !== "tunnel") {
        if (live.filter((r) => r.client === origin.client).length >= limits.perClient) return "client-full";
        const net = subnetKey(origin.client);
        if (live.filter((r) => subnetKey(r.client) === net).length >= limits.perSubnet) return "subnet-full";
      }
      const inPool = live.filter((r) => poolOf(r) === pool);
      const starter = starterOf({ ...origin, device });
      if (origin.codeless && inPool.filter((r) => starterOf(r) === starter).length >= MAX_CODELESS_PER_KEY) return "client-full";
      const victim = inPool.length >= limits.perListener ? evictionVictim(inPool, starter) : void 0;
      if (inPool.length >= limits.perListener && !victim) return "full";
      const id = randomBytes(32).toString("base64url");
      const confirmation = origin.codeless ? newCode(CONFIRM_CHARS) : void 0;
      const request = {
        id,
        device,
        challenge,
        expiresAt: now() + PAIR_TTL_MS,
        status: "pending",
        failures: 0,
        sessionFailures: /* @__PURE__ */ new Map(),
        hostGrant: false,
        ...origin,
        ...confirmation === void 0 ? {} : { confirmation }
      };
      requests = new Map([...kept.filter(([k]) => k !== victim?.id), [id, request]]);
      const expiresIn = Math.floor(PAIR_TTL_MS / 1e3);
      return confirmation === void 0 ? { requestId: id, expiresIn } : { requestId: id, expiresIn, confirmation: groupConfirmation(confirmation) };
    },
    get(id) {
      prune();
      return requests.get(id);
    },
    fail(id) {
      prune();
      const r = requests.get(id);
      if (!r || r.status !== "pending") return "gone";
      const failures = r.failures + 1;
      const status = failures >= MAX_CODE_FAILURES ? "failed" : "pending";
      requests = store({ ...r, failures, status });
      return status === "failed" ? "failed" : "retry";
    },
    failSession(id, session) {
      prune();
      const r = requests.get(id);
      if (!r || r.status !== "pending") return "gone";
      const count = (r.sessionFailures.get(session) ?? 0) + 1;
      const others = [...r.sessionFailures].filter(([k]) => k !== session);
      const kept = others.slice(Math.max(0, others.length - MAX_SESSIONS_PER_REQUEST + 1));
      requests = store({ ...r, sessionFailures: new Map([...kept, [session, count]]) });
      return count >= MAX_CODE_FAILURES ? "locked" : "retry";
    },
    sessionLocked(id, session) {
      prune();
      return (requests.get(id)?.sessionFailures.get(session) ?? 0) >= MAX_CODE_FAILURES;
    },
    setStatus(id, status, opts = {}) {
      prune();
      const r = requests.get(id);
      if (!r || r.status !== "pending") return false;
      requests = store({ ...r, status, hostGrant: status === "approved" && opts.hostGrant === true });
      return true;
    },
    confirmationMatches(id, input) {
      prune();
      const expected = requests.get(id)?.confirmation;
      const typed = normalizeConfirmation(input);
      const digest = (s) => createHmac("sha256", secret).update(`confirm:${s}`).digest();
      const equal = timingSafeEqual(digest(expected ?? "\0"), digest(typed ?? ""));
      return equal && expected !== void 0 && typed !== null;
    },
    exchange(id, verifier) {
      prune();
      const r = requests.get(id);
      if (!r) return { kind: "gone", reason: "expired" };
      if (!verifierMatches(r, verifier)) return { kind: "bad-verifier" };
      if (r.status === "denied" || r.status === "failed" || r.status === "cancelled") return { kind: "gone", reason: r.status };
      if (r.status === "pending") return { kind: "pending" };
      if (r.status === "claimed") return r.reply ? { kind: "replay", reply: r.reply } : { kind: "pending" };
      requests = store({ ...r, status: "claimed" });
      return { kind: "ok", device: r.device, keyProven: r.keyProven, hostGrant: r.hostGrant, codeless: r.codeless, via: r.via, registeredHere: r.registeredHere === true };
    },
    settle(id, reply) {
      const r = requests.get(id);
      if (r?.status === "claimed" && r.reply === void 0) requests = store({ ...r, reply });
    },
    release(id, opts = {}) {
      const r = requests.get(id);
      if (r?.status !== "claimed" || r.reply !== void 0) return;
      requests = store({ ...r, status: "approved", ...opts.registered || r.registeredHere ? { registeredHere: true } : {} });
    },
    cancel(id, verifier) {
      prune();
      const r = requests.get(id);
      if (!r) return "gone";
      if (!verifierMatches(r, verifier)) return "bad-verifier";
      if (r.status !== "pending") return "gone";
      requests = store({ ...r, status: "cancelled" });
      return "ok";
    },
    pending() {
      prune();
      return [...requests.values()].filter((r) => r.status === "pending");
    },
    denyWhere(match) {
      prune();
      const ids = [...requests.values()].filter((r) => r.status === "pending" && match(r)).map((r) => r.id);
      for (const id of ids) {
        const r = requests.get(id);
        if (r) requests = store({ ...r, status: "denied" });
      }
      return ids.length;
    },
    dropApprovedWhere(match) {
      prune();
      const ids = [...requests.values()].filter((r) => r.status === "approved" && match(r)).map((r) => r.id);
      for (const id of ids) {
        const r = requests.get(id);
        if (r) requests = store({ ...r, status: "denied", hostGrant: false });
      }
      return ids.length;
    }
  };
}
function verifierMatches(r, verifier) {
  const expected = Buffer.from(r.challenge);
  const got = Buffer.from(challengeOf(verifier));
  return got.length === expected.length && timingSafeEqual(got, expected);
}
function formatFingerprint(digest) {
  const hex = digest.toString("hex").slice(0, 32).toUpperCase();
  return hex.match(/.{4}/g)?.join(" ") ?? hex;
}
var relayFingerprint = (relayId) => formatFingerprint(createHash2("sha256").update(relayId, "utf8").digest());
var keyFingerprint = (publicKeyBase64) => formatFingerprint(createHash2("sha256").update(Buffer.from(publicKeyBase64, "base64")).digest());

// selfhost/proof.ts
import { createPrivateKey, createPublicKey, diffieHellman, hkdfSync, timingSafeEqual as timingSafeEqual2 } from "node:crypto";
var PROOF_CONTEXT = "pandaos-relay device-proof v1";
var KEY_INFO = "pandaos-relay device-proof key v1";
var PROOF = /^[A-Za-z0-9_-]{43}$/;
var PKCS8_PREFIX = Buffer.from("302e020100300506032b656e04220420", "hex");
var SPKI_PREFIX = Buffer.from("302a300506032b656e032100", "hex");
var proofBindingPair = (challenge) => `pair:${challenge}`;
var proofBindingCode = (code) => `code:${code}`;
var PROOF_BINDING_SIGN_IN_HOST = "sign-in-host";
var x25519PublicKey = (raw) => createPublicKey({ key: Buffer.concat([SPKI_PREFIX, raw]), format: "der", type: "spki" });
var x25519PrivateKey = (raw) => createPrivateKey({ key: Buffer.concat([PKCS8_PREFIX, raw]), format: "der", type: "pkcs8" });
function computeProof(privateKey, peerPublicKey, relayId, deviceId, binding) {
  const shared = diffieHellman({ privateKey, publicKey: peerPublicKey });
  if (shared.every((b) => b === 0)) return null;
  const info = `${PROOF_CONTEXT}|${relayId}|${deviceId}|${binding}`;
  return Buffer.from(hkdfSync("sha256", shared, Buffer.alloc(0), info, 32)).toString("base64url");
}
function createProofKey(sessionSecret, relayId) {
  const raw = Buffer.from(hkdfSync("sha256", Buffer.from(sessionSecret, "utf8"), Buffer.alloc(0), KEY_INFO, 32));
  const privateKey = x25519PrivateKey(raw);
  const der = createPublicKey(privateKey).export({ format: "der", type: "spki" });
  const publicKey = Buffer.from(der.subarray(der.length - 32)).toString("base64");
  const answer = (device, binding) => {
    try {
      return computeProof(privateKey, x25519PublicKey(Buffer.from(device.publicKey, "base64")), relayId, device.id, binding);
    } catch {
      return null;
    }
  };
  return {
    publicKey,
    verify(device, binding, proof) {
      if (typeof proof !== "string" || !PROOF.test(proof)) return false;
      const expected = answer(device, binding);
      if (expected === null) return false;
      return timingSafeEqual2(Buffer.from(expected), Buffer.from(proof));
    },
    answer
  };
}

// selfhost/unix-socket.ts
import { execFileSync } from "node:child_process";
import { chmodSync, chownSync, lstatSync, readFileSync, unlinkSync } from "node:fs";
var GROUP_NAME = /^[A-Za-z_][A-Za-z0-9_.-]{0,31}$/;
var isGroupSpec = (v) => /^\d{1,10}$/.test(v) || GROUP_NAME.test(v);
function removeStaleSocket(path) {
  try {
    if (lstatSync(path).isSocket()) unlinkSync(path);
    else throw new Error(`${path} exists and is not a socket`);
  } catch (err) {
    if (err.code !== "ENOENT") throw err;
  }
}
function groupFromFile(name, groupFile) {
  let text2;
  try {
    text2 = readFileSync(groupFile, "utf8");
  } catch {
    return null;
  }
  for (const line of text2.split("\n")) {
    const [entry, , gid] = line.split(":");
    if (entry === name && gid !== void 0 && /^\d+$/.test(gid)) return Number(gid);
  }
  return null;
}
function groupFromGetent(name) {
  try {
    const out = execFileSync("getent", ["group", name], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 5e3 });
    const gid = out.split(":")[2];
    return gid !== void 0 && /^\d+$/.test(gid) ? Number(gid) : null;
  } catch {
    return null;
  }
}
function resolveGroupId(spec, groupFile = "/etc/group") {
  if (/^\d+$/.test(spec)) return Number(spec);
  if (!GROUP_NAME.test(spec)) throw new Error(`invalid group name ${JSON.stringify(spec)}`);
  const gid = groupFromFile(spec, groupFile) ?? groupFromGetent(spec);
  if (gid === null) throw new Error(`unknown group ${JSON.stringify(spec)}`);
  return gid;
}
function listenUnix(server, path, mode, gid) {
  removeStaleSocket(path);
  return new Promise((resolve, reject) => {
    const previous = process.umask(511 & ~mode);
    const onError = (err) => {
      process.umask(previous);
      reject(err);
    };
    server.once("error", onError);
    server.listen(path, () => {
      process.umask(previous);
      server.off("error", onError);
      try {
        if (gid !== void 0) chownSync(path, -1, gid);
        chmodSync(path, mode);
      } catch (err) {
        server.close();
        return reject(err);
      }
      resolve();
    });
  });
}

// selfhost/admin.ts
var MAX_LINE_BYTES = 4096;
var SOCKET_MODE = 384;
var CLIENT_TIMEOUT_MS = 1e4;
function parseAdminCommand(v) {
  if (typeof v !== "object" || v === null) return "command must be an object";
  const c = v;
  const simple = ["pair", "enroll-host", "devices", "pending", "clear", "rotate-connect-secret", "delete-account"];
  if (simple.includes(c.cmd)) return { cmd: c.cmd };
  if (c.cmd === "revoke" || c.cmd === "deny" || c.cmd === "approve-code") {
    return typeof c.id === "string" && c.id.length > 0 && c.id.length <= 128 ? { cmd: c.cmd, id: c.id } : `${c.cmd} needs an id`;
  }
  if (c.cmd === "approve") {
    if (typeof c.id !== "string" || c.id.length === 0 || c.id.length > 128) return "approve needs an id";
    const grant = c.grant ?? "none";
    return grant === "control" || grant === "none" ? { cmd: "approve", id: c.id, grant } : "approve: grant must be control or none";
  }
  if (c.cmd === "sign-in-host") {
    const device = parseDevice(c.device);
    if (typeof device === "string") return `sign-in-host: ${device}`;
    const proof = c.device.proof ?? c.proof;
    if (proof === void 0) return { cmd: "sign-in-host", device };
    return typeof proof === "string" ? { cmd: "sign-in-host", device, proof } : "sign-in-host: proof must be a string";
  }
  return "unknown command (pair, approve, approve-code, enroll-host, sign-in-host, devices, pending, deny, clear, revoke, delete-account, rotate-connect-secret)";
}
var pendingView = (r, now) => ({
  requestId: r.id,
  name: r.device.name,
  platform: r.device.platform,
  id: r.device.id,
  fingerprint: keyFingerprint(r.device.publicKey),
  from: r.from,
  codeless: r.codeless,
  expiresIn: Math.max(0, Math.floor((r.expiresAt - now) / 1e3))
});
var namesRequest = (id) => (r) => isRequestId(id) && r.id === id || r.device.id === id.toLowerCase();
function denyRequest(relay, id) {
  const denied = denyLogged(relay, namesRequest(id));
  const withdrawn = withdrawLogged(relay, namesRequest(id));
  return denied + withdrawn > 0 ? { ok: true, denied, withdrawn } : { ok: false, error: "no pending or approved-but-uncollected pairing request with that request or device id" };
}
function denyLogged(relay, match) {
  let hits = [];
  const denied = relay.pairing.denyWhere((r) => {
    const m = match(r);
    if (m) hits = [...hits, r];
    return m;
  });
  for (const r of hits) relay.audit("pair.denied", { ...requestAudit(r), by: "admin", listener: "admin" });
  return denied;
}
function withdrawLogged(relay, match) {
  let hits = [];
  const withdrawn = relay.pairing.dropApprovedWhere((r) => {
    const m = match(r);
    if (m) hits = [...hits, r];
    return m;
  });
  for (const r of hits) relay.audit("pair.withdrawn", { ...requestAudit(r), by: "admin", listener: "admin", grant: r.hostGrant ? "control" : "none" });
  return withdrawn;
}
function revokeDevice(relay, id) {
  const publicKey = relay.hub.row(id.toLowerCase())?.publicKey;
  const withdrawn = withdrawLogged(relay, namesRequest(id));
  const out = relay.hub.revoke(id);
  if (out === "ok") relay.audit("device.revoked", { device: id.toLowerCase(), ...publicKey ? { fingerprint: keyFingerprint(publicKey) } : {}, by: "admin", listener: "admin" });
  if (out === "ok" || withdrawn > 0) return { ok: true, revoked: out === "ok", withdrawn };
  return { ok: false, error: out === "bad-id" ? "device id must be a UUID" : "device not found" };
}
var requestAudit = (r) => ({
  device: r.device.id,
  fingerprint: keyFingerprint(r.device.publicKey),
  codeless: r.codeless,
  request: requestLabel(r.id)
});
function approveCode(relay, id) {
  const r = onePending(relay, id);
  if (typeof r === "string") return { ok: false, error: r };
  return { ok: true, ...relay.pairing.mintCode("pair", r.id), request: pendingView(r, relay.now()) };
}
function onePending(relay, id) {
  const matches = relay.pairing.pending().filter(namesRequest(id));
  if (matches.length === 0) return "no pending pairing request with that request or device id (see `pending`)";
  if (matches.length > 1) return "several pending requests for that device; give the request id (see `pending`)";
  return matches[0];
}
function approveRequest(relay, id, grant) {
  const r = onePending(relay, id);
  if (typeof r === "string") return { ok: false, error: r };
  const check = relay.hub.canRegister(r.device);
  if (!check.ok) return { ok: false, status: check.status, error: check.error };
  const hostGrant = grant === "control" && relay.hub.hostId() !== void 0;
  const view = pendingView(r, relay.now());
  if (!relay.pairing.setStatus(r.id, "approved", { hostGrant })) return { ok: false, error: "that pairing request is no longer pending" };
  relay.audit(hostGrant ? "pair.approved-grant-control" : "pair.approved", { ...requestAudit(r), by: "admin", listener: "admin", grant: hostGrant ? "control" : "none" });
  return { ok: true, request: view, granted: hostGrant };
}
function rotateConnectSecret(relay, hooks) {
  const { connectSecret, deniedRequests, droppedApproved, clearedOffers } = relay.rotateConnectSecret();
  try {
    hooks.connectSecretRotated?.(connectSecret);
  } catch (err) {
    console.error(`admin: rotate-connect-secret: ${err instanceof Error ? err.message : String(err)}`);
    return { ok: false, error: "the secret was rotated, but the secret file could not be rewritten; see the relay log" };
  }
  return { ok: true, deniedRequests, droppedApproved, clearedOffers, secretFile: hooks.connectSecretRotated !== void 0 };
}
var notTheHostError = (id) => `device is already registered and is not this server's host; to sign it in as the host, revoke it first: sudo panda-connect revoke ${id}`;
async function signInHost(relay, device, proof) {
  const check = relay.hub.canRegister(device);
  if (!check.ok) return { ok: false, status: check.status, error: check.error };
  const recordedHost = relay.hub.hostId() === device.id;
  const keyProven = proof !== void 0 && relay.proof.verify(device, PROOF_BINDING_SIGN_IN_HOST, proof);
  if (relay.hub.isRegistered(device.id) && !recordedHost && !keyProven) return { ok: false, status: 409, error: notTheHostError(device.id) };
  const out = await relay.signIn(device, { listener: "admin", by: "admin" });
  const body = typeof out.body === "object" && out.body !== null ? out.body : {};
  if (out.status !== 200) return { ok: false, status: out.status, error: String(body.error ?? "sign-in failed") };
  relay.hub.setHostId(device.id);
  relay.audit("host.signed-in", { device: device.id, fingerprint: keyFingerprint(device.publicKey), listener: "admin", reason: keyProven ? "key-proof" : recordedHost ? "recorded-host" : "new" });
  return { ok: true, ...body, relay: { id: relay.relayId, proofKey: relay.proof.publicKey } };
}
async function executeAdminCommand(relay, command, hooks = {}) {
  return command.cmd === "sign-in-host" ? signInHost(relay, command.device, command.proof) : runAdminCommand(relay, command, hooks);
}
function runAdminCommand(relay, command, hooks = {}) {
  switch (command.cmd) {
    case "pair":
      return { ok: true, ...relay.pairing.mintCode("pair") };
    case "approve-code":
      return approveCode(relay, command.id);
    case "approve":
      return approveRequest(relay, command.id, command.grant);
    case "delete-account":
      relay.hub.deleteAccount();
      relay.audit("account.deleted", { by: "admin", listener: "admin" });
      return { ok: true };
    case "enroll-host":
      return { ok: true, ...relay.pairing.mintCode("enroll") };
    case "devices":
      return { ok: true, devices: relay.hub.devices().map((d) => ({ ...d, fingerprint: keyFingerprint(d.publicKey) })) };
    case "pending": {
      const now = relay.now();
      return { ok: true, requests: relay.pairing.pending().map((r) => pendingView(r, now)) };
    }
    case "deny":
      return denyRequest(relay, command.id);
    case "clear":
      return { ok: true, denied: denyLogged(relay, () => true) };
    case "rotate-connect-secret":
      return rotateConnectSecret(relay, hooks);
    case "revoke":
      return revokeDevice(relay, command.id);
  }
}
function handleConnection(relay, socket, hooks) {
  let buf = "";
  const reply = (body) => socket.end(`${JSON.stringify(body)}
`);
  socket.setEncoding("utf8");
  socket.setTimeout(CLIENT_TIMEOUT_MS, () => socket.destroy());
  socket.on("error", () => socket.destroy());
  socket.on("data", (chunk) => {
    buf += chunk;
    if (Buffer.byteLength(buf) > MAX_LINE_BYTES) return reply({ ok: false, error: "command too large" });
    const nl = buf.indexOf("\n");
    if (nl < 0) return;
    let parsed;
    try {
      parsed = JSON.parse(buf.slice(0, nl));
    } catch {
      return reply({ ok: false, error: "command is not JSON" });
    }
    const command = parseAdminCommand(parsed);
    if (typeof command === "string") return reply({ ok: false, error: command });
    socket.removeAllListeners("data");
    executeAdminCommand(relay, command, hooks).then(reply, (err) => {
      console.error(`admin: ${command.cmd} failed: ${err instanceof Error ? err.message : String(err)}`);
      reply({ ok: false, error: "command failed; see the relay log" });
    });
  });
}
async function startAdminSocket(relay, path, hooks = {}) {
  const server = createServer((socket) => handleConnection(relay, socket, hooks));
  await listenUnix(server, path, SOCKET_MODE);
  return server;
}
function closeAdminSocket(server, path) {
  return new Promise((resolve) => {
    server.close(() => {
      try {
        unlinkSync2(path);
      } catch {
      }
      resolve();
    });
  });
}
function adminRequest(path, command) {
  return new Promise((resolve, reject) => {
    const socket = connect(path);
    let buf = "";
    socket.setEncoding("utf8");
    socket.setTimeout(CLIENT_TIMEOUT_MS, () => socket.destroy(new Error("admin socket timed out")));
    socket.on("connect", () => socket.write(`${JSON.stringify(command)}
`));
    socket.on("data", (chunk) => {
      buf += chunk;
    });
    socket.on("error", reject);
    socket.on("end", () => {
      try {
        resolve(JSON.parse(buf.trim()));
      } catch {
        reject(new Error("the relay sent an unreadable reply"));
      }
    });
  });
}

// selfhost/http.ts
import { isIP } from "node:net";
import { Readable } from "node:stream";

// src/body.ts
async function readJsonCapped(request, max) {
  const reader = request.body?.getReader();
  if (!reader) return "invalid";
  const chunks = [];
  let total = 0;
  for (; ; ) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.byteLength;
    if (total > max) {
      await reader.cancel().catch(() => {
      });
      return "too-large";
    }
    chunks.push(value);
  }
  const bytes = new Uint8Array(total);
  let at = 0;
  for (const c of chunks) {
    bytes.set(c, at);
    at += c.byteLength;
  }
  try {
    return { value: JSON.parse(new TextDecoder().decode(bytes)) };
  } catch {
    return "invalid";
  }
}

// selfhost/http.ts
var BASE_HEADERS = { "cache-control": "no-store", "x-content-type-options": "nosniff" };
function sendJson(res, status, body, headers = {}) {
  const data = JSON.stringify(body);
  res.writeHead(status, { ...BASE_HEADERS, "content-type": "application/json", "content-length": Buffer.byteLength(data), ...headers });
  res.end(data);
}
var sendError = (res, status, error, headers = {}) => sendJson(res, status, { error }, headers);
function sendHtml(res, status, html, headers = {}) {
  res.writeHead(status, { ...BASE_HEADERS, "content-type": "text/html; charset=utf-8", "content-length": Buffer.byteLength(html), ...headers });
  res.end(html);
}
var isJsonContentType = (req) => /^application\/json\s*(;|$)/i.test(req.headers["content-type"] ?? "");
function readJson(req, max) {
  const declared = Number(req.headers["content-length"] ?? "0");
  if (Number.isFinite(declared) && declared > max) return Promise.resolve("too-large");
  const body = Readable.toWeb(req);
  const init = { method: "POST", body, duplex: "half" };
  return readJsonCapped(new Request("http://relay.invalid/", init), max);
}
function readText(req, max) {
  const declared = Number(req.headers["content-length"] ?? "0");
  if (Number.isFinite(declared) && declared > max) {
    req.resume();
    return Promise.resolve("too-large");
  }
  return new Promise((resolve, reject) => {
    let chunks = [];
    let total = 0;
    let over = false;
    req.on("data", (chunk) => {
      if (over) return;
      total += chunk.byteLength;
      if (total > max) {
        over = true;
        chunks = [];
        return resolve("too-large");
      }
      chunks = [...chunks, chunk];
    });
    req.on("end", () => {
      if (!over) resolve(Buffer.concat(chunks).toString("utf8"));
    });
    req.on("error", reject);
  });
}
function isLoopback(addr) {
  if (!addr) return false;
  const a = addr.startsWith("::ffff:") ? addr.slice(7) : addr;
  return a === "::1" || isIP(a) === 4 && a.startsWith("127.");
}
var TUNNEL_PEER = "ssh-tunnel";
var PROXY_PEER = "proxy";
function forwardedFor(req) {
  const xff = req.headers["x-forwarded-for"];
  const last = (Array.isArray(xff) ? xff.join(",") : xff ?? "").split(",").map((s) => s.trim()).filter(Boolean).pop();
  return last && isIP(last) ? last : null;
}
function clientIp(req, via) {
  if (via === "tunnel") return TUNNEL_PEER;
  if (via === "proxy") return forwardedFor(req) ?? PROXY_PEER;
  return req.socket.remoteAddress ?? "unknown";
}
function ipv6Groups(addr) {
  const a = addr.split("%")[0];
  if (isIP(a) !== 6) return null;
  const tail = /(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(a);
  const hex = tail ? `${a.slice(0, tail.index)}${(+tail[1] << 8 | +tail[2]).toString(16)}:${(+tail[3] << 8 | +tail[4]).toString(16)}` : a;
  const [head, rest] = hex.includes("::") ? hex.split("::") : [hex, void 0];
  const parse = (s) => s ? s.split(":").map((g) => parseInt(g, 16)) : [];
  const left = parse(head);
  const right = parse(rest);
  const groups = rest === void 0 ? left : [...left, ...Array(8 - left.length - right.length).fill(0), ...right];
  return groups.length === 8 ? groups : null;
}
function addressKey(addr) {
  const g = ipv6Groups(addr);
  if (!g) return addr;
  if (g.slice(0, 5).every((x) => x === 0) && g[5] === 65535) return `${g[6] >> 8}.${g[6] & 255}.${g[7] >> 8}.${g[7] & 255}`;
  return `${g.slice(0, 4).map((x) => x.toString(16)).join(":")}::/64`;
}
var clientKey = (req, via) => `${via}:${addressKey(clientIp(req, via))}`;
function requestProto(req, via, tls) {
  if (via === "tunnel") return "http";
  if (via === "tcp") return tls ? "https" : "http";
  const xfp = req.headers["x-forwarded-proto"];
  return typeof xfp === "string" && xfp.split(",")[0].trim().toLowerCase() === "https" ? "https" : "http";
}
function parseHost(header) {
  if (!header) return null;
  const m = /^(\[[0-9a-fA-F:.]+\]|[A-Za-z0-9.-]+)(?::(\d{1,5}))?$/.exec(header.trim());
  return m ? { hostname: m[1].toLowerCase().replace(/\.$/, ""), port: m[2] ?? "" } : null;
}
var LOOPBACK_HOSTS = ["localhost", "127.0.0.1", "[::1]"];
function hostAllowed(header, allowlist) {
  const host = parseHost(header);
  if (!host) return false;
  return allowlist.some((entry) => {
    const e = parseHost(entry);
    return e !== null && e.hostname === host.hostname && (e.port === "" || e.port === host.port);
  });
}
function parseCookies(header) {
  const out = /* @__PURE__ */ new Map();
  for (const part of (header ?? "").split(";")) {
    const i = part.indexOf("=");
    if (i > 0) out.set(part.slice(0, i).trim(), part.slice(i + 1).trim());
  }
  return out;
}

// selfhost/options.ts
import { hostname } from "node:os";
import { join } from "node:path";
import { parseArgs } from "node:util";
var DEFAULT_STATE_DIR = "/var/lib/pandaos-relay";
var ADMIN_COMMANDS = [
  "pair",
  "approve",
  "approve-code",
  "enroll-host",
  "sign-in-host",
  "devices",
  "pending",
  "deny",
  "clear",
  "revoke",
  "delete-account",
  "rotate-connect-secret"
];
var WITH_ARG = {
  revoke: "device-id",
  deny: "request-id|device-id",
  approve: "request-id|device-id",
  "approve-code": "request-id|device-id",
  "sign-in-host": "device-json"
};
var USAGE = `Usage:
  pandaos-relay [serve] [options]           run the relay
  pandaos-relay approve <request-id|device-id> [--grant control|none]
                                            approve one waiting request (see \`pending\`) as root, no code; with
                                            --grant control, the server's own host gives the device Control once it
                                            signs in (the only way to bind a host grant: no approval page does)
  pandaos-relay approve-code <request-id|device-id>
                                            mint a pairing code bound to one waiting request (see \`pending\`): it
                                            approves only that request, on any page; prints the device it is for
  pandaos-relay pair                        mint an unbound pairing code (compatibility): it approves whichever
                                            request it is typed into, and only on the code page off the SSH tunnel
  pandaos-relay enroll-host                 mint a code for a headless host (POST /v1/auth/code)
  pandaos-relay sign-in-host <device-json>  sign this server's own host in over the admin socket, no code and no
                                            rate limit; device-json is {"id","name","platform","publicKey"};
                                            prints {"token","account"} as JSON
  pandaos-relay devices | pending           list devices / pairing requests waiting for approval
  pandaos-relay deny <request-id|device-id> deny a waiting pairing request (its slot frees at once)
  pandaos-relay clear                       deny every waiting pairing request
  pandaos-relay revoke <device-id>          remove a device and close its socket (4001)
  pandaos-relay delete-account              remove every device (device tokens cannot delete the account)
  pandaos-relay rotate-connect-secret       replace the connect secret and rewrite --secret-file; signs nobody out

Options (environment variable in brackets):
  --listen <host:port>     address to bind [PANDAOS_RELAY_LISTEN], default ${DEFAULT_LISTEN_HOST}:${DEFAULT_PORT}
  --state-dir <dir>        state directory, created 0700 [PANDAOS_RELAY_STATE_DIR], default ${DEFAULT_STATE_DIR}
  --admin-socket <path>    admin Unix socket, mode 0600 [PANDAOS_RELAY_ADMIN_SOCKET], default <state-dir>/${ADMIN_SOCKET_FILE}
  --public-host <name>     Host header to accept besides localhost, repeatable [PANDAOS_RELAY_PUBLIC_HOSTS, comma separated]
  --name <name>            relay name shown on the pairing page [PANDAOS_RELAY_NAME], default the hostname
  --tls-cert <file> --tls-key <file>   serve HTTPS directly [PANDAOS_RELAY_TLS_CERT, PANDAOS_RELAY_TLS_KEY]
  --tunnel-socket <path>   Unix socket (0660) for SSH tunnels [PANDAOS_RELAY_TUNNEL_SOCKET]
  --tunnel-group <group>   group that owns the tunnel socket (and the id and secret files) [PANDAOS_RELAY_TUNNEL_GROUP]
  --proxy-socket <path>    Unix socket (0660) for a reverse proxy; the only place X-Forwarded-For counts [PANDAOS_RELAY_PROXY_SOCKET]
  --proxy-group <group>    group that owns the proxy socket, e.g. caddy [PANDAOS_RELAY_PROXY_GROUP]
  --host-socket <path>     Unix socket (0660) for this server's own PandaCode host, e.g. /run/panda-relay/host.sock
                           [PANDAOS_RELAY_HOST_SOCKET]: no pairing there; the only place the host can check it
                           reaches this relay (POST /v1/relay/attest) before it applies SSH-approval grants
  --host-group <group>     group that owns the host socket (the PandaCode host's) [PANDAOS_RELAY_HOST_GROUP]
  --id-file <path>         write the relay id here at startup, mode 0640 [PANDAOS_RELAY_ID_FILE]
  --secret-file <path>     write the connect secret here at startup, mode 0640, tunnel group [PANDAOS_RELAY_SECRET_FILE].
                           A pairing started on the tunnel socket with this secret is approved there without a code;
                           without it every approval needs a code from \`pair\`.
  --json                   admin commands: print the raw JSON reply`;
var list = (v) => (v ?? "").split(",").map((s) => s.trim()).filter(Boolean);
function parseListen(v) {
  const m = /^(.*):(\d{1,5})$/.exec(v);
  const host = m ? m[1] : v;
  const port = m ? Number(m[2]) : DEFAULT_PORT;
  if (!parseHost(host) || port < 0 || port > 65535) throw new Error(`--listen must be host:port, got ${JSON.stringify(v)}`);
  return { host: host.replace(/^\[(.*)\]$/, "$1"), port };
}
var nonEmpty = (v) => v === void 0 || v.trim() === "" ? void 0 : v.trim();
function socketOptions(values, env) {
  const pick = (flag, envName) => nonEmpty(values[flag]) ?? nonEmpty(env[envName]);
  const tunnelSocket = pick("tunnel-socket", "PANDAOS_RELAY_TUNNEL_SOCKET");
  const tunnelGroup = pick("tunnel-group", "PANDAOS_RELAY_TUNNEL_GROUP");
  const proxySocket = pick("proxy-socket", "PANDAOS_RELAY_PROXY_SOCKET");
  const proxyGroup = pick("proxy-group", "PANDAOS_RELAY_PROXY_GROUP");
  const hostSocket = pick("host-socket", "PANDAOS_RELAY_HOST_SOCKET");
  const hostGroup = pick("host-group", "PANDAOS_RELAY_HOST_GROUP");
  const idFile = pick("id-file", "PANDAOS_RELAY_ID_FILE");
  const secretFile = pick("secret-file", "PANDAOS_RELAY_SECRET_FILE");
  if (secretFile && !tunnelSocket) throw new Error("--secret-file needs --tunnel-socket");
  if (secretFile && secretFile === idFile) throw new Error("--secret-file and --id-file must differ");
  if (tunnelGroup && !tunnelSocket) throw new Error("--tunnel-group needs --tunnel-socket");
  if (proxyGroup && !proxySocket) throw new Error("--proxy-group needs --proxy-socket");
  if (hostGroup && !hostSocket) throw new Error("--host-group needs --host-socket");
  for (const g of [tunnelGroup, proxyGroup, hostGroup]) {
    if (g !== void 0 && !isGroupSpec(g)) throw new Error(`invalid group ${JSON.stringify(g)}`);
  }
  if (tunnelSocket && tunnelSocket === proxySocket) throw new Error("--tunnel-socket and --proxy-socket must differ");
  if (hostSocket && (hostSocket === tunnelSocket || hostSocket === proxySocket)) throw new Error("--host-socket must differ from the tunnel and proxy sockets");
  if (hostSocket && !hostSocket.startsWith("/")) throw new Error("--host-socket must be an absolute path");
  return { tunnelSocket, tunnelGroup, proxySocket, proxyGroup, hostSocket, hostGroup, idFile, secretFile };
}
function parseOptions(argv, env) {
  const { values, positionals } = parseArgs({
    args: argv,
    allowPositionals: true,
    options: {
      listen: { type: "string" },
      "state-dir": { type: "string" },
      "admin-socket": { type: "string" },
      "public-host": { type: "string", multiple: true },
      name: { type: "string" },
      "tls-cert": { type: "string" },
      "tls-key": { type: "string" },
      "tunnel-socket": { type: "string" },
      "tunnel-group": { type: "string" },
      "proxy-socket": { type: "string" },
      "proxy-group": { type: "string" },
      "host-socket": { type: "string" },
      "host-group": { type: "string" },
      "id-file": { type: "string" },
      "secret-file": { type: "string" },
      json: { type: "boolean" },
      grant: { type: "string" },
      help: { type: "boolean", short: "h" },
      version: { type: "boolean" }
    }
  });
  if (values.help) return { mode: "help" };
  if (values.version) return { mode: "version" };
  const stateDir = values["state-dir"] ?? env.PANDAOS_RELAY_STATE_DIR ?? DEFAULT_STATE_DIR;
  const adminSocket = values["admin-socket"] ?? env.PANDAOS_RELAY_ADMIN_SOCKET ?? join(stateDir, ADMIN_SOCKET_FILE);
  const [command = "serve", ...rest] = positionals;
  if (ADMIN_COMMANDS.includes(command)) {
    const arg = WITH_ARG[command];
    if (arg !== void 0 && rest.length !== 1) throw new Error(`usage: pandaos-relay ${command} <${arg}>`);
    if (arg === void 0 && rest.length > 0) throw new Error(`${command} takes no arguments`);
    if (values.grant !== void 0 && command !== "approve") throw new Error("--grant only goes with approve");
    if (values.grant !== void 0 && values.grant !== "control" && values.grant !== "none") throw new Error("--grant takes control or none");
    const grant = command === "approve" ? { grant: values.grant ?? "none" } : {};
    return { mode: "admin", command, id: rest[0], adminSocket, json: !!values.json, ...grant };
  }
  if (command !== "serve" || rest.length > 0) throw new Error(`unknown command ${JSON.stringify(command)}

${USAGE}`);
  const { host, port } = parseListen(values.listen ?? env.PANDAOS_RELAY_LISTEN ?? `${DEFAULT_LISTEN_HOST}:${DEFAULT_PORT}`);
  const publicHosts = [...(values["public-host"] ?? []).flatMap(list), ...list(env.PANDAOS_RELAY_PUBLIC_HOSTS)];
  const bad = publicHosts.find((h) => !parseHost(h));
  if (bad) throw new Error(`invalid public host ${JSON.stringify(bad)}`);
  const tlsCert = values["tls-cert"] ?? env.PANDAOS_RELAY_TLS_CERT;
  const tlsKey = values["tls-key"] ?? env.PANDAOS_RELAY_TLS_KEY;
  if (!!tlsCert !== !!tlsKey) throw new Error("--tls-cert and --tls-key go together");
  const name = (values.name ?? env.PANDAOS_RELAY_NAME ?? hostname()).trim();
  if (!name || name.length > 64 || /[\u0000-\u001f\u007f]/.test(name)) throw new Error("--name must be 1-64 printable characters");
  return { mode: "serve", host, port, stateDir, adminSocket, publicHosts, name, tlsCert, tlsKey, ...socketOptions(values, env) };
}

// selfhost/print-admin.ts
function printAdmin(o, reply, log = console.log) {
  if (o.json) return log(JSON.stringify(reply, null, 2));
  if (reply.ok !== true) throw new Error(displayText(reply.error ?? "the relay refused the command"));
  if (o.command === "sign-in-host") return log(JSON.stringify({ token: reply.token, account: reply.account, relay: reply.relay }));
  if (o.command === "pair" || o.command === "enroll-host") {
    const minutes = Math.round(Number(reply.expiresIn) / 60);
    log(o.command === "pair" ? `Pairing code: ${displayText(reply.code)}` : `Host enrollment code: ${displayText(reply.code)}`);
    log(o.command === "pair" ? `Type it on the PandaCode pairing page within ${minutes} minutes. It works once, on whichever request it is typed into, and not over SSH; prefer \`approve-code <request-id>\`.` : `Give it to the headless host within ${minutes} minutes (POST /v1/auth/code). It works once.`);
    return;
  }
  if (o.command === "approve-code") {
    const r = reply.request;
    log(`Pairing code for "${displayText(r.name)}" (${displayText(r.platform)}, device ${displayText(r.id)}) from ${displayText(r.from)}: ${displayText(reply.code)}`);
    log(`Key fingerprint ${displayText(r.fingerprint)}: check it matches the one PandaCode shows.`);
    return log(`Type it on that request's approval page within ${Math.round(Number(reply.expiresIn) / 60)} minutes. It approves only that request and works once.`);
  }
  if (o.command === "approve") {
    const r = reply.request;
    log(`Approved "${displayText(r.name)}" (${displayText(r.platform)}, device ${displayText(r.id)}) from ${displayText(r.from)}, key ${displayText(r.fingerprint)}.`);
    return log(reply.granted ? "It gets Control on this server's PandaCode host once it signs in." : `It has no access on this server's PandaCode host yet: once it has opened the server, grant it (panda-connect grant ${displayText(r.id)} control).`);
  }
  if (o.command === "delete-account") return log("Account deleted: every device was removed.");
  if (o.command === "revoke") {
    const head = reply.revoked === false ? "No device with that id was signed in." : "Revoked.";
    return log(`${head}${withdrawnNote(Number(reply.withdrawn ?? 0))}`);
  }
  if (o.command === "deny" || o.command === "clear") {
    return log(`Denied ${Number(reply.denied)} pairing request${reply.denied === 1 ? "" : "s"}.${withdrawnNote(Number(reply.withdrawn ?? 0))}`);
  }
  if (o.command === "rotate-connect-secret") {
    log(reply.secretFile ? "Connect secret replaced and the secret file rewritten." : "Connect secret replaced (no --secret-file to rewrite).");
    const denied = Number(reply.deniedRequests);
    const dropped = Number(reply.droppedApproved ?? 0);
    const deniedNote = denied > 0 ? ` ${denied} waiting SSH pairing request${denied === 1 ? " was" : "s were"} denied.` : "";
    const droppedNote = withdrawnNote(dropped, " (codeless, or carrying a Control grant)");
    const cleared = Number(reply.clearedOffers ?? 0);
    const clearedNote = cleared > 0 ? ` ${cleared} Control grant offer${cleared === 1 ? " was" : "s were"} withdrawn.` : "";
    return log(`Devices stay signed in.${deniedNote}${droppedNote}${clearedNote}`);
  }
  if (o.command === "devices") {
    const devices = reply.devices;
    if (devices.length === 0) return log("No devices.");
    for (const r of devices) log(`${displayText(r.id)}  ${displayText(r.name)} (${displayText(r.platform)}, ${r.online ? r.host ? "online, host" : "online" : "offline"})  key ${displayText(r.fingerprint)}`);
    return;
  }
  const requests = reply.requests;
  if (requests.length === 0) return log("No pairing requests waiting.");
  for (const r of requests) {
    log(`${displayText(r.requestId)}  ${displayText(r.name)} (${displayText(r.platform)}, device ${displayText(r.id)}) from ${displayText(r.from)}${r.codeless ? ", no code needed" : ""}  key ${displayText(r.fingerprint)}  expires in ${Number(r.expiresIn)}s`);
  }
}
function withdrawnNote(n, what = "") {
  if (!(n > 0)) return "";
  return ` Withdrew ${n} approved request${n === 1 ? "" : "s"} waiting for collection${what}: ${n === 1 ? "it" : "they"} will not sign in.`;
}

// selfhost/identity.ts
import { randomBytes as randomBytes2 } from "node:crypto";
import { chmodSync as chmodSync2, chownSync as chownSync2, closeSync, fsyncSync, openSync, renameSync, unlinkSync as unlinkSync3, writeSync } from "node:fs";
function writeIdFile(path, relayId, gid) {
  writeGroupFile(path, `${relayId}
`, ID_FILE_MODE, gid, "id file");
}
function writeSecretFile(path, secret, gid) {
  writeGroupFile(path, `${secret}
`, SECRET_FILE_MODE, gid, "secret file");
}
function writeGroupFile(path, content, mode, gid, what) {
  const tmp = `${path}.${process.pid}.${randomBytes2(6).toString("hex")}.tmp`;
  let fd;
  try {
    fd = openSync(tmp, "wx", 384);
    writeSync(fd, content);
    fsyncSync(fd);
    closeSync(fd);
    fd = void 0;
    if (gid !== void 0) chownSync2(tmp, -1, gid);
    chmodSync2(tmp, mode);
    renameSync(tmp, path);
  } catch (err) {
    if (fd !== void 0) {
      try {
        closeSync(fd);
      } catch {
      }
    }
    try {
      unlinkSync3(tmp);
    } catch {
    }
    throw new Error(`cannot write the ${what} ${path}: ${err instanceof Error ? err.message : String(err)}`);
  }
}

// selfhost/server.ts
import { createServer as createHttpServer, STATUS_CODES } from "node:http";
import { createServer as createHttpsServer } from "node:https";

// node_modules/ws/wrapper.mjs
var import_stream = __toESM(require_stream(), 1);
var import_extension = __toESM(require_extension(), 1);
var import_permessage_deflate = __toESM(require_permessage_deflate(), 1);
var import_receiver = __toESM(require_receiver(), 1);
var import_sender = __toESM(require_sender(), 1);
var import_subprotocol = __toESM(require_subprotocol(), 1);
var import_websocket = __toESM(require_websocket(), 1);
var import_websocket_server = __toESM(require_websocket_server(), 1);
var wrapper_default = import_websocket.default;

// src/policy.ts
var keyChanged = (existingPublicKey, publicKey) => existingPublicKey !== void 0 && existingPublicKey !== publicKey;
var issuedAfterRegistration = (iat, registeredAt) => iat >= registeredAt;
var tokenCurrent = (claim, row) => claim.gen === void 0 ? issuedAfterRegistration(claim.iat, row.registered_at) : claim.gen === row.gen;
var isStale = (lastActivityMs, nowMs) => nowMs - lastActivityMs >= STALE_MS;
var hostChanged = (stored, enabled) => stored !== (enabled ? 1 : 0);

// src/routes.ts
function isKnownRoute(path) {
  return path === "/v1/connect" || path === "/v1/account" || path === "/v1/devices" || path === "/v1/token" || path === "/v1/push/devices" || path.startsWith("/v1/devices/");
}

// src/token.ts
var enc = new TextEncoder();
function b64url(bytes) {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
function unb64url(s) {
  if (!/^[A-Za-z0-9_-]*$/.test(s)) return null;
  try {
    const bin = atob(s.replace(/-/g, "+").replace(/_/g, "/").padEnd(Math.ceil(s.length / 4) * 4, "="));
    return Uint8Array.from(bin, (c) => c.charCodeAt(0));
  } catch {
    return null;
  }
}
var keys = /* @__PURE__ */ new Map();
function hmacKey(secret) {
  let key = keys.get(secret);
  if (!key) {
    key = crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign", "verify"]);
    key.catch(() => keys.delete(secret));
    keys.set(secret, key);
  }
  return key;
}
async function signToken(secret, acct, dev, nowSeconds, gen) {
  const claims = { acct, dev, iat: nowSeconds, exp: nowSeconds + TOKEN_TTL_SECONDS, ...gen === void 0 ? {} : { gen } };
  const payload = b64url(enc.encode(JSON.stringify(claims)));
  const sig = await crypto.subtle.sign("HMAC", await hmacKey(secret), enc.encode(payload));
  return `${payload}.${b64url(new Uint8Array(sig))}`;
}
async function verifyToken(secret, token, nowSeconds) {
  const parts = token.split(".");
  if (parts.length !== 2) return null;
  const sig = unb64url(parts[1]);
  if (!sig) return null;
  if (!await crypto.subtle.verify("HMAC", await hmacKey(secret), sig, enc.encode(parts[0]))) return null;
  const raw = unb64url(parts[0]);
  if (!raw) return null;
  try {
    const c = JSON.parse(new TextDecoder().decode(raw));
    if (typeof c.acct !== "string" || typeof c.dev !== "string" || typeof c.iat !== "number" || typeof c.exp !== "number") return null;
    if (c.gen !== void 0 && typeof c.gen !== "number") return null;
    return c.exp > nowSeconds ? c : null;
  } catch {
    return null;
  }
}

// selfhost/server.ts
import { unlinkSync as unlinkSync5 } from "node:fs";

// selfhost/hub.ts
import { randomBytes as randomBytes3 } from "node:crypto";

// src/bucket.ts
var fullBucket = (now) => ({ tokens: RATE_BURST, at: now });
function take(bucket, now) {
  const elapsed = Math.max(0, now - bucket.at) / 1e3;
  const tokens = Math.min(RATE_BURST, bucket.tokens + elapsed * RATE_PER_SEC);
  return tokens >= 1 ? { ok: true, bucket: { tokens: tokens - 1, at: now } } : { ok: false, bucket: { tokens, at: now } };
}

// src/push.ts
var PLATFORMS = ["ios", "android"];
var CONTROL2 = /[\u0000-\u001f\u007f]/;
function parsePushRegistration(v) {
  if (typeof v !== "object" || v === null) return "body is required";
  const d = v;
  if (!PLATFORMS.includes(String(d.platform))) return "platform must be ios or android";
  if (typeof d.token !== "string" || !d.token || d.token.length > MAX_PUSH_TOKEN_CHARS || CONTROL2.test(d.token)) {
    return `token must be 1-${MAX_PUSH_TOKEN_CHARS} characters`;
  }
  return { platform: d.platform, token: d.token };
}
function parseNotifyBody(v) {
  if (typeof v !== "object" || v === null) return "notify.body is required";
  const b = v;
  if (b.kind !== "waiting" && b.kind !== "finished") return "notify.body.kind must be waiting or finished";
  if (typeof b.count !== "number" || !Number.isInteger(b.count) || b.count < 0 || b.count > 99) {
    return "notify.body.count must be an integer from 0 to 99";
  }
  return { kind: b.kind, count: b.count };
}
function shouldNotify(now, previous, next) {
  if (!previous) return true;
  if (next.kind !== previous.kind) return true;
  if (next.kind === "waiting" && next.count > 0) return now - previous.at >= NOTIFY_COALESCE_MS / 2;
  return now - previous.at >= NOTIFY_COALESCE_MS;
}
function notifyTexts(body) {
  if (body.kind === "waiting") {
    return { title: "PandaCode", body: body.count > 1 ? `${body.count} tasks need your attention` : "A task needs your attention" };
  }
  return { title: "PandaCode", body: body.count > 1 ? `${body.count} tasks finished` : "A task finished" };
}
var apnsPayload = (body) => ({
  aps: { alert: notifyTexts(body), sound: "default" },
  url: "pandacode://inbox"
});
var b64url2 = (bytes) => {
  const view = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  let binary = "";
  for (const byte of view) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
};
async function apnsJwt(keyP8Base64, keyId, teamId, now) {
  const der = Uint8Array.from(atob(keyP8Base64.replace(/\s/g, "")), (c) => c.charCodeAt(0));
  const key = await crypto.subtle.importKey("pkcs8", der, { name: "ECDSA", namedCurve: "P-256" }, false, ["sign"]);
  const head = b64url2(new TextEncoder().encode(JSON.stringify({ alg: "ES256", kid: keyId })));
  const claims = b64url2(new TextEncoder().encode(JSON.stringify({ iss: teamId, iat: now })));
  const signed = await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, key, new TextEncoder().encode(`${head}.${claims}`));
  return `${head}.${claims}.${b64url2(signed)}`;
}
async function fcmAccessToken(serviceAccountJson, now) {
  const account = JSON.parse(serviceAccountJson);
  if (!account.client_email || !account.private_key) throw new Error("service account is missing fields");
  const head = b64url2(new TextEncoder().encode(JSON.stringify({ alg: "RS256", typ: "JWT" })));
  const claims = b64url2(new TextEncoder().encode(JSON.stringify({
    iss: account.client_email,
    scope: "https://www.googleapis.com/auth/firebase.messaging",
    aud: "https://oauth2.googleapis.com/token",
    iat: now,
    exp: now + 3600
  })));
  const key = await crypto.subtle.importKey(
    "pkcs8",
    pemBody(account.private_key),
    { name: "RSASSA-PKCS1-v1_5" },
    false,
    ["sign"]
  );
  const signed = await crypto.subtle.sign("RSASSA-PKCS1-v1_5", key, new TextEncoder().encode(`${head}.${claims}`));
  const jwt = `${head}.${claims}.${b64url2(signed)}`;
  const res = await fetch("https://oauth2.googleapis.com/token", {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ grant_type: "urn:ietf:params:oauth:grant-type:jwt-bearer", assertion: jwt })
  });
  if (!res.ok) throw new Error(`token exchange failed: ${res.status}`);
  const body = await res.json();
  if (!body.access_token) throw new Error("token exchange returned no access_token");
  return body.access_token;
}
var pemBody = (pem) => Uint8Array.from(atob(pem.replace(/-----[A-Z ]+-----/g, "").replace(/\s+/g, "")), (c) => c.charCodeAt(0));
async function deliverPush(env, registration, body) {
  if (registration.platform === "ios") {
    if (!env.APNS_KEY || !env.APNS_KEY_ID || !env.APNS_TEAM_ID || !env.APNS_TOPIC) return false;
    const jwt = await apnsJwt(env.APNS_KEY, env.APNS_KEY_ID, env.APNS_TEAM_ID, Math.floor(Date.now() / 1e3));
    const res2 = await fetch(`https://api.push.apple.com/3/device/${encodeURIComponent(registration.token)}`, {
      method: "POST",
      headers: { authorization: `bearer ${jwt}`, "apns-topic": env.APNS_TOPIC, "apns-push-type": "alert", "apns-priority": "10", "content-type": "application/json" },
      body: JSON.stringify(apnsPayload(body))
    });
    if (!res2.ok) throw new Error(`apns refused: ${res2.status}`);
    return true;
  }
  if (!env.FCM_SERVICE_ACCOUNT || !env.FCM_PROJECT_ID) return false;
  const accessToken = await fcmAccessToken(env.FCM_SERVICE_ACCOUNT, Math.floor(Date.now() / 1e3));
  const { title, body: text2 } = notifyTexts(body);
  const res = await fetch(`https://fcm.googleapis.com/v1/projects/${encodeURIComponent(env.FCM_PROJECT_ID)}/messages:send`, {
    method: "POST",
    headers: { authorization: `Bearer ${accessToken}`, "content-type": "application/json" },
    body: JSON.stringify({ message: { token: registration.token, notification: { title, body: text2 }, data: { url: "pandacode://inbox" } } })
  });
  if (!res.ok) throw new Error(`fcm refused: ${res.status}`);
  return true;
}

// src/frames.ts
var byteLength = (s) => new TextEncoder().encode(s).byteLength;
function parseClientFrame(raw) {
  if (typeof raw !== "string") return { kind: "invalid", error: "frames must be text" };
  if (raw.length > MAX_FRAME_BYTES || raw.length * 3 > MAX_FRAME_BYTES && byteLength(raw) > MAX_FRAME_BYTES) return { kind: "invalid", error: "frame too large" };
  let v;
  try {
    v = JSON.parse(raw);
  } catch {
    return { kind: "invalid", error: "frame is not JSON" };
  }
  if (typeof v !== "object" || v === null || Array.isArray(v)) return { kind: "invalid", error: "frame must be an object" };
  const f = v;
  if (f.kind === "host") {
    return typeof f.enabled === "boolean" ? { kind: "host", enabled: f.enabled } : { kind: "invalid", error: "host.enabled must be a boolean" };
  }
  if (f.kind === "notify") {
    const body = parseNotifyBody(f.body);
    return typeof body === "string" ? { kind: "invalid", error: body } : { kind: "notify", body };
  }
  if (f.kind !== void 0) return { kind: "invalid", error: "unknown frame kind" };
  if (!isUuid(f.to)) return { kind: "invalid", error: "to must be a device id" };
  if (typeof f.body !== "string") return { kind: "invalid", error: "body must be a string" };
  if (f.ref !== void 0 && (typeof f.ref !== "string" || f.ref.length > MAX_REF_CHARS)) {
    return { kind: "invalid", error: `ref must be a string of at most ${MAX_REF_CHARS} characters` };
  }
  const to = f.to.toLowerCase();
  return f.ref === void 0 ? { kind: "send", to, body: f.body } : { kind: "send", to, body: f.body, ref: f.ref };
}
var MEMBER = String.raw`"(to|ref)"\s*:\s*"([^"\\]*)"`;
var LEADING = new RegExp(String.raw`^\s*\{\s*((?:${MEMBER}\s*,\s*)+)`);
var TRAILING = new RegExp(String.raw`((?:,\s*${MEMBER}\s*)+)\}\s*$`);
var MEMBERS = new RegExp(MEMBER, "g");
function scanSendTarget(raw) {
  const found = {};
  const head = LEADING.exec(raw.slice(0, RATE_LIMITED_SCAN_CHARS))?.[1] ?? "";
  const tail = TRAILING.exec(raw.slice(-RATE_LIMITED_SCAN_CHARS))?.[1] ?? "";
  for (const run of [head, tail]) for (const m of run.matchAll(MEMBERS)) found[m[1]] ??= m[2];
  if (!isUuid(found.to)) return null;
  const to = found.to.toLowerCase();
  const ref = found.ref;
  return ref !== void 0 && ref.length <= MAX_REF_CHARS ? { to, ref } : { to };
}
var forwardFrame = (from, to, body) => JSON.stringify({ from, to, body });
var errorFrame = (error) => JSON.stringify({ kind: "error", error });
var undeliverableFrame = (to, reason, ref) => JSON.stringify(ref === void 0 ? { kind: "undeliverable", to, reason } : { kind: "undeliverable", to, ref, reason });
var presenceFrame = (devices) => JSON.stringify({ kind: "presence", devices });

// selfhost/hub.ts
function withoutHostId(s, id) {
  if (s.hostId === void 0 || id !== void 0 && s.hostId !== id) return s;
  const { hostId: _dropped, ...rest } = s;
  return rest;
}
var NOT_THE_HOST = "only this server's own host may host; other devices stay clients";
var ASCII_ORDER = (a, b) => a.name < b.name ? -1 : a.name > b.name ? 1 : 0;
function createHub(store, now, pushEnv = {}) {
  const conns = /* @__PURE__ */ new Set();
  const departed = /* @__PURE__ */ new WeakSet();
  let buckets = /* @__PURE__ */ new Map();
  let lastNotify;
  const row = (id) => store.get().devices.find((d) => d.id === id);
  const rows = () => [...store.get().devices].sort(ASCII_ORDER);
  const updateDevice = (id, patch) => store.update((s) => s.devices.some((d) => d.id === id) ? { ...s, devices: s.devices.map((d) => d.id === id ? patch(d) : d) } : s);
  const mayHost = (id) => store.get().hostId === id;
  const socketsOf = (device) => [...conns].filter((c) => device === void 0 || c.device === device);
  const send = (ws, data) => {
    try {
      ws.send(data);
    } catch {
    }
  };
  const hasRoom = (ws, data) => ws.bufferedAmount + Buffer.byteLength(data) <= MAX_RECIPIENT_BUFFERED_BYTES;
  const close = (c, code, reason) => {
    departed.add(c.ws);
    if (c.ws.readyState !== wrapper_default.OPEN) return;
    try {
      c.ws.close(code, reason);
    } catch {
    }
  };
  const live = (c, t) => c.ws.readyState === wrapper_default.OPEN && !departed.has(c.ws) && !isStale(c.lastPing ?? c.joinedAt, t);
  const online = (id) => {
    const t = now();
    return socketsOf(id).some((c) => live(c, t));
  };
  const markGone = (device) => {
    if (!online(device)) updateDevice(device, (d) => ({ ...d, host: false, lastSeen: now() }));
  };
  const reap = (device) => {
    const t = now();
    const gone = /* @__PURE__ */ new Set();
    for (const c of socketsOf(device)) {
      if (c.ws.readyState !== wrapper_default.OPEN || departed.has(c.ws) || live(c, t)) continue;
      close(c, 4002, "no ping");
      gone.add(c.device);
    }
    for (const d of gone) markGone(d);
    return gone.size > 0;
  };
  const devices = () => {
    const t = now();
    return rows().map((r) => {
      const isOnline = online(r.id);
      const view = { id: r.id, name: r.name, platform: r.platform, publicKey: r.publicKey, host: isOnline && r.host && mayHost(r.id), online: isOnline, lastSeen: r.lastSeen };
      return r.hostGrant && r.hostGrant.until > t ? { ...view, hostGrant: { id: r.hostGrant.id, scope: r.hostGrant.scope } } : view;
    });
  };
  const broadcastPresence = () => {
    reap();
    const frame = presenceFrame(devices());
    const t = now();
    for (const c of conns) if (live(c, t)) send(c.ws, frame);
  };
  const left = (c) => {
    markGone(c.device);
    broadcastPresence();
  };
  const notify = (frame, c) => {
    const r = row(c.device);
    if (!r || !r.host) return send(c.ws, errorFrame("only hosts notify"));
    if (!shouldNotify(now(), lastNotify, frame.body)) return;
    lastNotify = { kind: frame.body.kind, at: now() };
    const tokens = store.get().push;
    if (tokens.length === 0) return;
    void Promise.allSettled(tokens.map((t) => deliverPush(pushEnv, { platform: t.platform, token: t.token }, frame.body))).then((results) => {
      const failed = results.filter((r2) => r2.status === "rejected").length;
      if (failed > 0) console.error(`push: ${failed}/${tokens.length} deliveries failed`);
    });
  };
  const onMessage = (c, data, isBinary) => {
    const message = isBinary ? new ArrayBuffer(0) : data.toString();
    const t = now();
    if (message === "ping") {
      c.lastPing = t;
      return send(c.ws, "pong");
    }
    const spent = take(buckets.get(c.device) ?? fullBucket(t), t);
    buckets = new Map(buckets).set(c.device, spent.bucket);
    if (!spent.ok && typeof message !== "string") return send(c.ws, errorFrame("rate limit exceeded"));
    if (!spent.ok && message.length > RATE_LIMITED_PARSE_CHARS) {
      const target = scanSendTarget(message);
      return send(c.ws, target ? undeliverableFrame(target.to, "rate", target.ref) : errorFrame("rate limit exceeded"));
    }
    const frame = parseClientFrame(message);
    if (!spent.ok) return send(c.ws, frame.kind === "send" ? undeliverableFrame(frame.to, "rate", frame.ref) : errorFrame("rate limit exceeded"));
    if (frame.kind === "invalid") return send(c.ws, errorFrame(frame.error));
    if (frame.kind === "host") {
      if (frame.enabled && !mayHost(c.device)) return send(c.ws, errorFrame(NOT_THE_HOST));
      if (!hostChanged(row(c.device)?.host ? 1 : 0, frame.enabled)) return;
      updateDevice(c.device, (d) => ({ ...d, host: frame.enabled }));
      return broadcastPresence();
    }
    if (frame.kind === "notify") return notify(frame, c);
    if (reap(frame.to)) broadcastPresence();
    const targets = socketsOf(frame.to).filter((s) => live(s, t));
    if (targets.length === 0) return send(c.ws, undeliverableFrame(frame.to, "offline", frame.ref));
    const out = forwardFrame(c.device, frame.to, frame.body);
    const ready = targets.filter((s) => hasRoom(s.ws, out));
    if (ready.length === 0) return send(c.ws, undeliverableFrame(frame.to, "rate", frame.ref));
    for (const s of ready) send(s.ws, out);
  };
  const canRegister = (d) => {
    const existing = row(d.id);
    if (keyChanged(existing?.publicKey, d.publicKey)) return { ok: false, status: 409, error: "device key changed" };
    if (!existing && store.get().devices.length >= MAX_DEVICES) return { ok: false, status: 403, error: `device limit reached (${MAX_DEVICES})` };
    return { ok: true, gen: existing?.gen ?? 0 };
  };
  return {
    row,
    canRegister,
    isRegistered: (id) => row(id.toLowerCase()) !== void 0,
    hostId: () => store.get().hostId,
    setHostId(rawId) {
      const id = rawId.toLowerCase();
      store.update((s) => s.hostId === id ? s : { ...s, hostId: id });
    },
    offerHostGrant(rawId) {
      const id = rawId.toLowerCase();
      const host = store.get().hostId;
      if (!host || host === id || !row(id)) return false;
      const offer = { id: randomBytes3(16).toString("base64url"), scope: "control", until: now() + GRANT_OFFER_TTL_MS };
      updateDevice(id, (d) => ({ ...d, hostGrant: offer }));
      broadcastPresence();
      return true;
    },
    clearHostGrants() {
      const t = now();
      const offered = store.get().devices.filter((d) => d.hostGrant !== void 0);
      if (offered.length === 0) return 0;
      store.update((s) => ({ ...s, devices: s.devices.map(({ hostGrant: _offer, ...d }) => d) }));
      broadcastPresence();
      return offered.filter((d) => (d.hostGrant?.until ?? 0) > t).length;
    },
    register(d) {
      const check = canRegister(d);
      if (!check.ok) return check;
      const existing = row(d.id);
      if (existing) {
        return { ok: true, gen: existing.gen };
      }
      const t = now();
      const gen = randomBytes3(4).readUInt32BE(0);
      const record = { id: d.id, name: d.name, platform: d.platform, publicKey: d.publicKey, host: false, lastSeen: t, registeredAt: Math.floor(t / 1e3), gen };
      store.update((s) => ({ ...s, devices: [...s.devices, record] }));
      return { ok: true, gen };
    },
    devices,
    listDevices() {
      if (reap()) broadcastPresence();
      return devices();
    },
    join(ws, device, host) {
      const t = now();
      for (const old of socketsOf(device)) close(old, 4e3, "replaced by a newer connection");
      const c = { ws, device, joinedAt: t };
      conns.add(c);
      ws.on("message", (data, isBinary) => onMessage(c, data, isBinary));
      ws.on("error", () => {
      });
      ws.on("close", () => {
        conns.delete(c);
        if (departed.has(ws)) return;
        departed.add(ws);
        left(c);
      });
      updateDevice(device, (d) => ({ ...d, lastSeen: t, host: mayHost(device) && (host ?? d.host) }));
      broadcastPresence();
    },
    revoke(rawId) {
      const id = rawId.toLowerCase();
      if (!isUuid(id)) return "bad-id";
      if (!row(id)) return "not-found";
      store.update((s) => withoutHostId({ ...s, devices: s.devices.filter((d) => d.id !== id), push: s.push.filter((p) => p.deviceId !== id) }, id));
      buckets = new Map([...buckets].filter(([k]) => k !== id));
      for (const c of socketsOf(id)) close(c, 4001, "revoked");
      broadcastPresence();
      return "ok";
    },
    deleteAccount() {
      for (const c of socketsOf()) close(c, 4001, "signed out");
      store.update((s) => withoutHostId({ ...s, devices: [], push: [] }));
      buckets = /* @__PURE__ */ new Map();
    },
    pushRegister(device, body) {
      const registration = parsePushRegistration(body);
      if (typeof registration === "string") return registration;
      const t = now();
      store.update((s) => {
        const others = s.push.filter((p) => !(p.deviceId === device && p.token === registration.token));
        const mine = others.filter((p) => p.deviceId === device && p.platform === registration.platform).sort((a, b) => b.createdAt - a.createdAt);
        const keep = new Set(mine.slice(0, MAX_PUSH_TOKENS_PER_DEVICE - 1));
        const pruned = others.filter((p) => !(p.deviceId === device && p.platform === registration.platform) || keep.has(p));
        return { ...s, push: [...pruned, { deviceId: device, platform: registration.platform, token: registration.token, createdAt: t }] };
      });
      return null;
    },
    sweep() {
      if (reap()) broadcastPresence();
    },
    closeAll(code, reason) {
      for (const c of socketsOf()) close(c, code, reason);
    }
  };
}

// selfhost/connect-proof.ts
import { createHmac as createHmac2, randomBytes as randomBytes4, timingSafeEqual as timingSafeEqual3 } from "node:crypto";
var CONNECT_PROOF_CONTEXT = "pandaos-relay connect-secret v1";
var NONCE_TTL_MS = 6e4;
var MAX_SPENT_NONCES = 4096;
var NONCE = /^[A-Za-z0-9_-]{54}$/;
var MAC = /^[A-Za-z0-9_-]{43}$/;
var TAG_INFO = "pandaos-relay connect-nonce v1";
function connectProofMac(connectSecret, nonce, challenge) {
  return createHmac2("sha256", Buffer.from(connectSecret, "utf8")).update(`${CONNECT_PROOF_CONTEXT}|${nonce}|${challenge}`).digest("base64url");
}
function createConnectNonces(sessionSecret, now) {
  let spent = /* @__PURE__ */ new Map();
  const tagOf = (head) => createHmac2("sha256", sessionSecret).update(TAG_INFO).update(head).digest().subarray(0, 16);
  const prune = () => {
    const t = now();
    if ([...spent.values()].some((expiresAt) => expiresAt <= t)) spent = new Map([...spent].filter(([, expiresAt]) => expiresAt > t));
  };
  const liveUntil2 = (nonce) => {
    const raw = Buffer.from(nonce, "base64url");
    if (raw.length !== 40) return null;
    const head = raw.subarray(0, 24);
    if (!timingSafeEqual3(tagOf(head), raw.subarray(24))) return null;
    const issuedAt = Number(raw.readBigUInt64BE(0));
    const t = now();
    return issuedAt <= t && t < issuedAt + NONCE_TTL_MS ? issuedAt + NONCE_TTL_MS : null;
  };
  return {
    issue() {
      const head = Buffer.alloc(24);
      head.writeBigUInt64BE(BigInt(Math.max(0, Math.floor(now()))), 0);
      randomBytes4(16).copy(head, 8);
      return { nonce: Buffer.concat([head, tagOf(head)]).toString("base64url"), expiresIn: Math.floor(NONCE_TTL_MS / 1e3) };
    },
    verify(connectSecret, challenge, proof) {
      if (typeof proof !== "object" || proof === null || Array.isArray(proof)) return "malformed";
      const { nonce, mac } = proof;
      if (typeof nonce !== "string" || !NONCE.test(nonce) || typeof mac !== "string" || !MAC.test(mac)) return "malformed";
      if (connectSecret.length === 0) return "mismatch";
      prune();
      const expiresAt = liveUntil2(nonce);
      if (expiresAt === null || spent.has(nonce)) return "stale";
      const expected = Buffer.from(connectProofMac(connectSecret, nonce, challenge));
      if (!timingSafeEqual3(expected, Buffer.from(mac))) return "mismatch";
      if (spent.size >= MAX_SPENT_NONCES) return "stale";
      spent = new Map(spent).set(nonce, expiresAt);
      return "ok";
    }
  };
}

// selfhost/host-attest.ts
var ATTEST_PATH = "/v1/relay/attest";
var attestBinding = (nonce) => `host-attest:${nonce}`;
var NONCE2 = /^[A-Za-z0-9_-]{43}$/;
async function attest(ctx, device, req, res) {
  if (!isJsonContentType(req)) return sendError(res, 415, "Content-Type must be application/json");
  const read = await readJson(req, MAX_AUTH_BODY_BYTES);
  if (read === "too-large") return sendError(res, 413, "request too large", { connection: "close" });
  const body = read === "invalid" ? null : read.value;
  const nonce = typeof body === "object" && body !== null ? body.nonce : void 0;
  if (typeof nonce !== "string" || !NONCE2.test(nonce)) return sendError(res, 400, "nonce must be 32 random bytes, base64url");
  const publicKey = ctx.publicKeyOf(device);
  if (publicKey === void 0) return sendError(res, 401, "device is not registered");
  const proof = ctx.proof.answer({ id: device, publicKey }, attestBinding(nonce));
  if (proof === null) return sendError(res, 400, "this device's key cannot be attested");
  return sendJson(res, 200, { proof });
}

// selfhost/pair-routes.ts
import { createHmac as createHmac3, randomBytes as randomBytes5, timingSafeEqual as timingSafeEqual4 } from "node:crypto";

// selfhost/page.ts
import { createHash as createHash3 } from "node:crypto";
var STYLE = `body{font:16px/1.5 system-ui,sans-serif;max-width:32rem;margin:3rem auto;padding:0 1rem;color:#1d1d1f;background:#fafafa}
main{background:#fff;border:1px solid #ddd;border-radius:12px;padding:1.5rem 2rem}
h1{font-size:1.3rem;margin-top:0}dl{display:grid;grid-template-columns:auto 1fr;gap:.25rem 1rem}dt{color:#666}dd{margin:0;word-break:break-word}
code,.fp{font-family:ui-monospace,monospace}input[type=text]{font:1.2rem ui-monospace,monospace;letter-spacing:.1em;padding:.4rem;width:100%;box-sizing:border-box;text-transform:uppercase}
.row{display:flex;gap:.75rem;margin-top:1rem}button{font:inherit;padding:.5rem 1rem;border-radius:8px;border:1px solid #888;background:#fff}
button.primary{background:#1d1d1f;color:#fff;border-color:#1d1d1f}.error{color:#b00020}.muted{color:#666;font-size:.9rem}`;
var STYLE_HASH = `sha256-${createHash3("sha256").update(STYLE).digest("base64")}`;
var PAGE_CSP = `default-src 'none'; style-src '${STYLE_HASH}'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'`;
function escapeHtml(s) {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c] ?? c);
}
function prose(s) {
  return escapeHtml(s).replace(/`([^`]+)`/g, "<code>$1</code>");
}
function layout(relayName, title, body) {
  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="same-origin"><title>${escapeHtml(title)} \xB7 ${escapeHtml(relayName)}</title><style>${STYLE}</style></head>
<body><main>${body}</main></body></html>`;
}
var APPROVE_GRANT = "control";
var approveCommand = (requestId) => `sudo panda-connect approve ${requestId} --grant ${APPROVE_GRANT}`;
var grantCommand = (deviceId, level = APPROVE_GRANT) => `sudo panda-connect grant ${deviceId} ${level}`;
function codeField(requestId, unboundCodes) {
  const unbound = unboundCodes ? ` A code from <code>sudo panda-connect pair</code> also works here, but it is not tied to this request: it approves whichever request it is typed into.` : ` Over SSH only a code made for this request works.`;
  return `<label for="code">Pairing code</label>
<input type="text" id="code" name="code" autocomplete="off" autocapitalize="characters" spellcheck="false" maxlength="32" placeholder="XXXXX-XXXXX" autofocus>
<p class="muted">On the server, run <code>${escapeHtml(approveCommand(requestId))}</code>. It shows the device and key fingerprint it is for, and prints a code that approves only this request. Codes expire after 10 minutes and work once. Approve and Deny both need a code.${unbound}</p>
<p class="muted">With <code>--grant ${APPROVE_GRANT}</code> it gives the device Control on this server's PandaCode host once the device reaches it: it can follow and steer existing tasks and answer their approvals, but not start new ones. To let it start tasks, run it with <code>--grant full</code> instead.</p>`;
}
var TUNNEL_NOTE = `<p class="muted">This request was started over SSH with this server's connect secret, so it needs no pairing code. Anyone who can read that secret over SSH, including a script running as that user, can start requests of their own: approve only if you just chose Connect to PandaOS in PandaCode, and the confirmation, device name and key fingerprint match what PandaCode shows.</p>`;
var CONFIRM_FIELD = `<label for="confirmation">Confirmation from PandaCode</label>
<input type="text" id="confirmation" name="confirmation" autocomplete="off" autocapitalize="characters" spellcheck="false" maxlength="16" placeholder="XXX-XXX" required>
<p class="muted">Type the confirmation shown in PandaCode's Connect to PandaOS dialog. Only that dialog shows it. Approve and Deny both need it.</p>`;
function codelessButtons(v) {
  const buttons = `<div class="row"><button class="primary" type="submit" name="action" value="approve">Approve</button>
<button type="submit" name="action" value="deny">Deny</button></div>`;
  if (!v.grantable) return buttons;
  return `${buttons}
<p class="muted">Approving here signs this device in without any access on this server's PandaCode host. To also give it Control (follow and steer the server's tasks and answer their approvals; starting new tasks needs Full), run as root on the server instead: <code>${escapeHtml(approveCommand(v.requestId))}</code>. Already approved here? Grant it with <code>${escapeHtml(grantCommand(v.deviceId))}</code> once it has opened the server.</p>`;
}
function approvalPage(v) {
  const error = v.error ? `<p class="error" role="alert">${prose(v.error)}</p>` : "";
  return layout(v.relayName, "Connect a device", `<h1>Connect a device to ${escapeHtml(v.relayName)}</h1>
<p>A PandaCode app asked to pair with this server. Approve only if this is your device and its key fingerprint matches the one PandaCode shows.</p>
<dl><dt>Device</dt><dd>${escapeHtml(v.deviceName)}</dd><dt>Platform</dt><dd>${escapeHtml(v.platform)}</dd>
<dt>Key fingerprint</dt><dd class="fp">${escapeHtml(v.fingerprint)}</dd>
<dt>Requested from</dt><dd>${escapeHtml(v.from)}</dd>
<dt>Relay ID</dt><dd class="fp">${escapeHtml(v.relayFingerprint)}</dd></dl>
<p class="muted">The relay ID only names this relay; anyone can read it. What proves you reached your server is its https certificate or, over SSH, its host key.</p>
${error}
<form method="post" action="/connect">
<input type="hidden" name="request" value="${escapeHtml(v.requestId)}">
<input type="hidden" name="csrf" value="${escapeHtml(v.csrf)}">
${v.codeless ? `${CONFIRM_FIELD}
${TUNNEL_NOTE}
${codelessButtons(v)}` : `${codeField(v.requestId, v.unboundCodes)}
<div class="row"><button class="primary" type="submit" name="action" value="approve">Approve</button>
<button type="submit" name="action" value="deny">Deny</button></div>`}
</form>`);
}
function messagePage(relayName, title, message) {
  return layout(relayName, title, `<h1>${escapeHtml(title)}</h1><p>${prose(message)}</p>`);
}
var RETURN = "Return to PandaCode: it finishes signing in on its own, and you can close this page.";
function approvedMessage(via, deviceId, state = "approved") {
  if (state === "approved") {
    switch (via) {
      case "approve-code":
        return `${RETURN} The \`sudo panda-connect approve\` still waiting in the server's terminal then grants it access here.`;
      case "granted":
        return `${RETURN} It then gets Control on this server's PandaCode host, with nothing more to run.`;
      case "codeless":
        return `${RETURN} It has no access on this server's PandaCode host yet: in PandaCode, choose Grant on the Connect to PandaOS dialog's Done step (Control, or Full to also start new tasks), and PandaCode grants it over SSH for you. Or, once the device has opened the server, run \`${grantCommand(deviceId)}\` as root on the server.`;
      case "grant":
        return `${RETURN} It has no access on this server's PandaCode host yet: once it has opened the server, run \`${grantCommand(deviceId)}\` as root on the server.`;
      case "unknown":
        return RETURN;
    }
  }
  return via === "granted" ? `This device is signed in and gets Control on this server's PandaCode host. Next, to let it start new tasks: run \`${grantCommand(deviceId, "full")}\` on the server.` : `This device is signed in. Next: if PandaCode shows it as waiting for approval, run \`${grantCommand(deviceId)}\` on the server.`;
}
var approvedPage = (relayName, via, deviceId, state = "approved") => messagePage(relayName, "Device approved", approvedMessage(via, deviceId, state));
var deniedPage = (relayName) => messagePage(relayName, "Request denied", "The device was not connected. Return to PandaCode.");
var goneRequestPage = (relayName) => messagePage(relayName, "Request expired", "This pairing request is no longer valid. Return to PandaCode and choose Connect to PandaOS again.");
var cancelledPage = (relayName) => messagePage(relayName, "Request cancelled", "PandaCode cancelled this pairing request, so nothing was approved. To connect, choose Connect to PandaOS in PandaCode again.");
var lockedPage = (relayName) => messagePage(relayName, "Too many wrong answers", "This page was stopped after too many wrong confirmations. The request is still open: reload the page and type the confirmation exactly as PandaCode's Connect to PandaOS dialog shows it.");
var failedPage = (relayName) => messagePage(relayName, "Too many wrong codes", "This pairing request was stopped after too many wrong codes. Return to PandaCode and choose Connect to PandaOS again.");

// selfhost/pair-routes.ts
var LANES = ["tcp", "tunnel", "proxy", "tunnel-secret", "tunnel-page"];
var aboutRequest = (r) => ({
  device: r.device.id,
  fingerprint: keyFingerprint(r.device.publicKey),
  codeless: r.codeless,
  request: requestLabel(r.id)
});
var CSRF_COOKIE = "pandaos_pair";
var PAGE_HEADERS = {
  "content-security-policy": PAGE_CSP,
  "x-frame-options": "DENY",
  "referrer-policy": "same-origin",
  "cross-origin-opener-policy": "same-origin",
  "cross-origin-resource-policy": "same-origin"
};
async function jsonBody(req, res) {
  if (!isJsonContentType(req)) {
    req.resume();
    sendError(res, 415, "Content-Type must be application/json");
    return null;
  }
  const read = await readJson(req, MAX_AUTH_BODY_BYTES);
  if (read === "too-large") {
    sendError(res, 413, "request too large", { connection: "close" });
    return null;
  }
  const v = read === "invalid" ? null : read.value;
  if (typeof v !== "object" || v === null || Array.isArray(v)) {
    sendError(res, 400, "body must be a JSON object");
    return null;
  }
  return v;
}
var alreadyRegisteredError = (id) => `device is already registered; to connect it again, revoke it first on the server: sudo panda-connect revoke ${id}`;
var reRegisterAllowed = (ctx, device, keyProven) => keyProven || !ctx.hub.isRegistered(device.id);
function codelessRequest(ctx, requestId) {
  const r = isRequestId(requestId) ? ctx.pairing.get(requestId) : void 0;
  return r && r.codeless && r.via === "tunnel" ? r : void 0;
}
var laneFor = (via, proven) => via === "tunnel" && proven ? "tunnel-secret" : via;
var pageLane = (ctx, via, requestId) => via === "tunnel" && codelessRequest(ctx, requestId) !== void 0 ? "tunnel-page" : via;
var laneKey = (lane, client, requestId) => lane === "tunnel-page" ? `${client}#${requestId}` : client;
function pairNonce(ctx, via, req, res) {
  req.resume();
  if (via !== "tunnel") return sendError(res, 404, "connect nonces are only issued on the SSH tunnel");
  sendJson(res, 200, ctx.connectNonces.issue(), { "cache-control": "no-store" });
}
var PLAIN_SECRET_ERROR = "the relay connect secret is never sent as-is: send secretProof (POST /v1/pair/nonce first); update PandaCode";
var SECRET_MISMATCH_ERROR = "the relay connect secret does not match";
var STALE_NONCE_ERROR = "the connect nonce expired or was already used; ask for a new one";
async function pairStart(ctx, via, req, res) {
  const client = clientKey(req, via);
  const tooMany = () => sendError(res, 429, "too many pairing attempts");
  if (via !== "tunnel" && !ctx.budgets[via].auth(client)) return tooMany();
  const body = await jsonBody(req, res);
  if (!body) return;
  const presented = body.secretProof !== void 0 && body.secretProof !== null;
  const proof = via === "tunnel" && presented && isChallenge(body.challenge) ? ctx.connectNonces.verify(ctx.connectSecret(), body.challenge, body.secretProof) : "mismatch";
  const codeless = via === "tunnel" && presented && proof === "ok";
  if (via === "tunnel" && !ctx.budgets[laneFor(via, codeless)].auth(client)) return tooMany();
  if (via === "tunnel" && body.secret !== void 0 && body.secret !== null) return sendError(res, 400, PLAIN_SECRET_ERROR);
  const device = parseDevice(body.device);
  if (typeof device === "string") return sendError(res, 400, device);
  if (!isChallenge(body.challenge)) return sendError(res, 400, "challenge must be base64url(SHA-256(verifier))");
  if (via === "tunnel" && presented && !codeless) return sendError(res, 403, proof === "stale" ? STALE_NONCE_ERROR : SECRET_MISMATCH_ERROR);
  const check = ctx.hub.canRegister(device);
  if (!check.ok) return sendError(res, check.status, check.error);
  const keyProven = body.proof !== void 0 && ctx.proof.verify(device, proofBindingPair(body.challenge), body.proof);
  if (!reRegisterAllowed(ctx, device, keyProven)) return sendError(res, 409, alreadyRegisteredError(device.id));
  const from = via === "tunnel" ? "SSH tunnel" : clientIp(req, via);
  const started = ctx.pairing.start(device, body.challenge, { from, via, client, codeless, keyProven });
  if (started === "full") return sendError(res, 429, "too many pending pairing requests");
  if (started === "client-full") {
    return sendError(res, 429, codeless ? "a pairing request for this device key is already waiting" : "too many pending pairing requests from this address");
  }
  if (started === "subnet-full") return sendError(res, 429, "too many pending pairing requests from this network");
  ctx.audit("pair.started", {
    device: device.id,
    fingerprint: keyFingerprint(device.publicKey),
    listener: via,
    codeless,
    request: requestLabel(started.requestId)
  });
  sendJson(res, 200, { ...started, codeless, connectPath: `/connect?request=${started.requestId}` });
}
async function pairCancel(ctx, via, req, res) {
  const key = clientKey(req, via);
  const tooMany = () => sendError(res, 429, "too many requests");
  if (via !== "tunnel" && !ctx.budgets[via].poll(key)) return tooMany();
  const body = await jsonBody(req, res);
  if (!body) return;
  if (via === "tunnel" && !ctx.budgets[laneFor(via, ownsCodeless(ctx, body))].poll(key)) return tooMany();
  if (!isRequestId(body.requestId) || !isVerifier(body.verifier)) return sendError(res, 400, "requestId and verifier are required");
  const out = ctx.pairing.cancel(body.requestId, body.verifier);
  if (out === "bad-verifier") return sendError(res, 403, "verifier does not match");
  if (out === "gone") return sendError(res, 410, "pairing request expired or is no longer pending");
  const r = ctx.pairing.get(body.requestId);
  if (r) ctx.audit("pair.cancelled", { ...aboutRequest(r), listener: via, by: "app" });
  sendJson(res, 200, { ok: true });
}
function ownsCodeless(ctx, body) {
  const r = codelessRequest(ctx, body.requestId);
  return r !== void 0 && isVerifier(body.verifier) && challengeOf(body.verifier) === r.challenge;
}
var GONE_ERRORS = {
  expired: "pairing request expired",
  denied: "pairing request was denied",
  failed: "pairing request was stopped after too many wrong codes",
  cancelled: "pairing request was cancelled"
};
async function authPair(ctx, via, req, res) {
  const key = clientKey(req, via);
  const tooMany = () => sendError(res, 429, "too many requests", { "retry-after": String(POLL_RETRY_SECONDS * 5) });
  if (via !== "tunnel" && !ctx.budgets[via].poll(key)) return tooMany();
  const body = await jsonBody(req, res);
  if (!body) return;
  if (via === "tunnel" && !ctx.budgets[laneFor(via, ownsCodeless(ctx, body))].poll(key)) return tooMany();
  if (!isRequestId(body.requestId) || !isVerifier(body.verifier)) return sendError(res, 400, "requestId and verifier are required");
  const result = ctx.pairing.exchange(body.requestId, body.verifier);
  if (result.kind === "gone") return sendError(res, 410, GONE_ERRORS[result.reason]);
  if (result.kind === "bad-verifier") return sendError(res, 403, "verifier does not match");
  if (result.kind === "pending") return sendError(res, 428, "waiting for approval", { "retry-after": String(POLL_RETRY_SECONDS) });
  if (result.kind === "replay") return sendJson(res, result.reply.status, result.reply.body);
  let reply;
  const wasRegistered = ctx.hub.isRegistered(result.device.id);
  try {
    reply = await claimReply(ctx, via, result);
  } catch (error) {
    ctx.pairing.release(body.requestId, { registered: !wasRegistered && ctx.hub.isRegistered(result.device.id) });
    throw error;
  }
  ctx.pairing.settle(body.requestId, reply);
  sendJson(res, reply.status, reply.body);
}
async function claimReply(ctx, via, result) {
  if (!reRegisterAllowed(ctx, result.device, result.keyProven || result.registeredHere)) {
    return { status: 409, body: { error: alreadyRegisteredError(result.device.id) } };
  }
  const out = await ctx.signIn(result.device, {
    listener: via,
    codeless: result.codeless,
    grant: result.hostGrant ? "control" : "none",
    by: "pairing"
  });
  if (out.status !== 200 || typeof out.body !== "object" || out.body === null) return out;
  const granted = result.hostGrant && ctx.hub.offerHostGrant(result.device.id);
  return { status: 200, body: { ...out.body, ...serverHost(ctx, granted) } };
}
function serverHost(ctx, granted) {
  const id = ctx.hub.hostId();
  const row = id === void 0 ? void 0 : ctx.hub.row(id);
  return row ? { host: { id: row.id, name: row.name }, hostGrant: granted ? "control" : null } : { hostGrant: null };
}
var sharedLocalKey = (req, via) => via === "tunnel" || via === "tcp" && isLoopback(req.socket.remoteAddress);
async function authCode(ctx, via, req, res) {
  const key = clientKey(req, via);
  const tooMany = () => sendError(res, 429, "too many wrong codes; wait 10 minutes", { "retry-after": String(Math.floor(CODE_FAILURE_WINDOW_MS / 1e3)) });
  const budgets = ctx.budgets[via];
  if (!budgets.auth(key)) return sendError(res, 429, "too many sign-in attempts");
  const blocked = budgets.codeFailures.blocked(key);
  if (blocked && !sharedLocalKey(req, via)) return tooMany();
  const body = await jsonBody(req, res);
  if (!body) return;
  if (typeof body.code !== "string" || body.code.length > 64) return sendError(res, 400, "code is required");
  const device = parseDevice(body.device);
  if (typeof device === "string") return sendError(res, 400, device);
  const check = ctx.hub.canRegister(device);
  if (!check.ok) return sendError(res, check.status, check.error);
  const keyProven = body.proof !== void 0 && ctx.proof.verify(device, proofBindingCode(body.code), body.proof);
  if (!reRegisterAllowed(ctx, device, keyProven)) return sendError(res, 409, alreadyRegisteredError(device.id));
  if (ctx.pairing.useCode("enroll", body.code) !== "ok") {
    budgets.codeFailures.fail(key);
    return blocked ? tooMany() : sendError(res, 403, "invalid or expired code");
  }
  const out = await ctx.signIn(device, { listener: via, by: "enroll-code", codeless: false, grant: "none" });
  sendJson(res, out.status, out.body);
}
var csrfFor = (secret, via, requestId, nonce) => createHmac3("sha256", secret).update(`csrf:${via}:${requestId}:${nonce}`).digest("base64url");
function csrfSession(secret, via, requestId, cookieHeader, field) {
  const nonce = parseCookies(cookieHeader).get(CSRF_COOKIE);
  if (!nonce || !/^[A-Za-z0-9_-]{43}$/.test(nonce)) return null;
  const expected = Buffer.from(csrfFor(secret, via, requestId, nonce));
  const got = Buffer.from(field);
  return got.length === expected.length && timingSafeEqual4(got, expected) ? nonce : null;
}
function renderApproval(ctx, via, req, res, requestId, status, error, session) {
  const r = ctx.pairing.get(requestId);
  if (!r) return sendHtml(res, 410, goneRequestPage(ctx.name), PAGE_HEADERS);
  const nonce = session ?? randomBytes5(32).toString("base64url");
  const secure = requestProto(req, via, ctx.tls) === "https" ? "; Secure" : "";
  const cookie = `${CSRF_COOKIE}=${nonce}; Path=/connect; HttpOnly; SameSite=Strict; Max-Age=${Math.floor(PAIR_TTL_MS / 1e3)}${secure}`;
  const html = approvalPage({
    relayName: ctx.name,
    relayFingerprint: ctx.relayFingerprint,
    requestId,
    csrf: csrfFor(ctx.secret, via, requestId, nonce),
    deviceName: r.device.name,
    deviceId: r.device.id,
    platform: r.device.platform,
    fingerprint: keyFingerprint(r.device.publicKey),
    from: r.from,
    codeless: codelessHere(via, r),
    grantable: codelessHere(via, r) && ctx.hub.hostId() !== void 0,
    unboundCodes: via !== "tunnel",
    error
  });
  sendHtml(res, status, html, { ...PAGE_HEADERS, "set-cookie": cookie });
}
var codelessHere = (via, r) => via === "tunnel" && r.codeless && r.via === "tunnel";
function connectPage(ctx, via, req, res, url) {
  const id = url.searchParams.get("request") ?? "";
  const lane = pageLane(ctx, via, id);
  const budget = lane === "tunnel-page" ? ctx.budgets[lane].auth : ctx.budgets[lane].poll;
  if (!budget(laneKey(lane, clientKey(req, via), id))) {
    return sendHtml(res, 429, messagePage(ctx.name, "Slow down", "Too many requests. Wait a minute and reload."), PAGE_HEADERS);
  }
  const r = isRequestId(id) ? ctx.pairing.get(id) : void 0;
  if (!r || r.status !== "pending") return closedPage(ctx, res, r);
  renderApproval(ctx, via, req, res, id, 200);
}
function closedPage(ctx, res, r) {
  const page = (status, html) => sendHtml(res, status, html, PAGE_HEADERS);
  switch (r?.status) {
    case "approved":
    case "claimed":
      return page(200, approvedPage(ctx.name, r.hostGrant ? "granted" : "unknown", r.device.id, r.status));
    case "denied":
      return page(410, deniedPage(ctx.name));
    case "failed":
      return page(410, failedPage(ctx.name));
    case "cancelled":
      return page(410, cancelledPage(ctx.name));
    default:
      return page(410, goneRequestPage(ctx.name));
  }
}
function sameOrigin(ctx, via, req) {
  const origin = req.headers.origin;
  const host = req.headers.host;
  if (typeof origin !== "string" || !host) return false;
  const fetchSite = req.headers["sec-fetch-site"];
  if (fetchSite !== void 0 && fetchSite !== "same-origin") return false;
  if (origin === "null") return fetchSite === "same-origin";
  return origin.toLowerCase() === `${requestProto(req, via, ctx.tls)}://${host.toLowerCase()}`;
}
var CONFIRMATION_MISMATCH = "That confirmation does not match this request. Type the one PandaCode shows in its Connect to PandaOS dialog.";
async function connectSubmit(ctx, via, req, res) {
  const page = (status, title, message) => sendHtml(res, status, messagePage(ctx.name, title, message), PAGE_HEADERS);
  const tooMany = () => page(429, "Slow down", "Too many attempts. Wait a minute and try again.");
  const key = clientKey(req, via);
  if (via !== "tunnel" && !ctx.budgets[via].auth(key)) return tooMany();
  if (!sameOrigin(ctx, via, req)) return page(403, "Forbidden", "This form must be submitted from the page this server showed.");
  if (!/^application\/x-www-form-urlencoded\b/i.test(req.headers["content-type"] ?? "")) return page(415, "Unsupported", "Unsupported form encoding.");
  const raw = await readText(req, MAX_FORM_BODY_BYTES);
  if (raw === "too-large") return sendHtml(res, 413, messagePage(ctx.name, "Too large", "The form was too large."), { ...PAGE_HEADERS, connection: "close" });
  const form = new URLSearchParams(raw);
  const requestId = form.get("request") ?? "";
  const session = isRequestId(requestId) ? csrfSession(ctx.secret, via, requestId, req.headers.cookie, form.get("csrf") ?? "") : null;
  if (via === "tunnel") {
    const lane = submitLane(ctx, form, requestId, session);
    if (!ctx.budgets[lane].auth(laneKey(lane, key, requestId))) {
      if (lane === "tunnel-page" && session !== null && (form.get("confirmation") ?? "").trim() !== "") ctx.pairing.failSession(requestId, session);
      return tooMany();
    }
  }
  if (!isRequestId(requestId)) return sendHtml(res, 410, goneRequestPage(ctx.name), PAGE_HEADERS);
  if (session === null) return page(403, "Page expired", "This page is out of date. Reload it and try again.");
  const r = ctx.pairing.get(requestId);
  if (!r || r.status !== "pending") return closedPage(ctx, res, r);
  if (r.codeless && ctx.pairing.sessionLocked(requestId, session)) return sendHtml(res, 403, lockedPage(ctx.name), PAGE_HEADERS);
  const deny = form.get("action") === "deny";
  if (!deny) {
    const check = ctx.hub.canRegister(r.device);
    if (!check.ok) return page(check.status, "Cannot connect this device", check.status === 409 ? `A device with this id is already connected with a different key. Revoke it first with \`sudo panda-connect revoke ${r.device.id}\`.` : check.error);
    if (!reRegisterAllowed(ctx, r.device, r.keyProven)) {
      return page(409, "Cannot connect this device", `A device with this id is already connected to this server. To connect it again, revoke it first with \`sudo panda-connect revoke ${r.device.id}\`.`);
    }
  }
  const proven = codelessHere(via, r) ? confirmationProof(ctx, form, requestId, deny) : codeProof(ctx, via, form, requestId, deny);
  if (!proven.ok) {
    if (proven.counted) {
      const miss = countMiss(ctx, r, session);
      ctx.audit(miss === "failed" ? "pair.failed" : "pair.wrong-answer", {
        ...aboutRequest(r),
        listener: via,
        by: "page",
        reason: miss === "failed" ? "too-many-wrong" : miss === "locked" ? "session-locked" : proven.reason
      });
      if (miss === "failed") return sendHtml(res, 410, failedPage(ctx.name), PAGE_HEADERS);
      if (miss === "locked") return sendHtml(res, 403, lockedPage(ctx.name), PAGE_HEADERS);
      if (miss === "gone") return closedPage(ctx, res, ctx.pairing.get(requestId));
    }
    return renderApproval(ctx, via, req, res, requestId, 403, proven.error, session);
  }
  if (deny) {
    ctx.pairing.setStatus(requestId, "denied");
    ctx.audit("pair.denied", { ...aboutRequest(r), listener: via, by: "page" });
    return sendHtml(res, 200, deniedPage(ctx.name), PAGE_HEADERS);
  }
  ctx.pairing.setStatus(requestId, "approved");
  ctx.audit("pair.approved", {
    ...aboutRequest(r),
    listener: via,
    by: proven.via === "approve-code" ? "bound-code" : codelessHere(via, r) ? "confirmation" : "code",
    grant: "none"
  });
  sendHtml(res, 200, approvedPage(ctx.name, proven.via, r.device.id, "approved"), PAGE_HEADERS);
}
function submitLane(ctx, form, requestId, session) {
  if (codelessRequest(ctx, requestId) === void 0) return "tunnel";
  const answered = session !== null && !ctx.pairing.sessionLocked(requestId, session) && ctx.pairing.confirmationMatches(requestId, (form.get("confirmation") ?? "").trim());
  return answered ? "tunnel-secret" : "tunnel-page";
}
function countMiss(ctx, r, session) {
  return r.codeless ? ctx.pairing.failSession(r.id, session) : ctx.pairing.fail(r.id);
}
var DENY_NEEDS_CONFIRMATION = "To deny this request, type the confirmation PandaCode shows, then choose Deny.";
var denyNeedsCode = (requestId) => `To deny this request, type a code for it, then choose Deny. On the server, run \`${approveCommand(requestId)}\`, or deny it there with \`sudo panda-connect deny ${requestId}\`.`;
function confirmationProof(ctx, form, requestId, deny) {
  const typed = (form.get("confirmation") ?? "").trim();
  if (deny && typed === "") return { ok: false, counted: false, error: DENY_NEEDS_CONFIRMATION };
  if (!ctx.pairing.confirmationMatches(requestId, typed)) return { ok: false, counted: true, error: CONFIRMATION_MISMATCH, reason: "wrong-confirmation" };
  return { ok: true, via: "codeless" };
}
function codeProof(ctx, via, form, requestId, deny) {
  const typed = (form.get("code") ?? "").trim();
  if (deny && typed === "") return { ok: false, counted: false, error: denyNeedsCode(requestId) };
  const used = ctx.pairing.useCode("pair", typed, { request: requestId, allowUnbound: via !== "tunnel" });
  if (used === "unbound") {
    return { ok: false, counted: false, error: `Over SSH this page needs a code made for this request. On the server, run \`${approveCommand(requestId)}\` and type the code it prints.` };
  }
  if (used !== "ok" && used !== "ok-unbound") {
    return { ok: false, counted: true, reason: "wrong-code", error: `That code is not valid for this request. Check it, or run \`${approveCommand(requestId)}\` for a new one.` };
  }
  return { ok: true, via: used === "ok" ? "approve-code" : "grant" };
}

// selfhost/store.ts
import { randomBytes as randomBytes6 } from "node:crypto";
import { chmodSync as chmodSync3, closeSync as closeSync2, existsSync, fsyncSync as fsyncSync2, mkdirSync, openSync as openSync2, readFileSync as readFileSync2, renameSync as renameSync2, statSync, unlinkSync as unlinkSync4, writeSync as writeSync2 } from "node:fs";
import { join as join2 } from "node:path";

// src/config.ts
var MIN_SECRET_CHARS = 32;

// selfhost/store.ts
var DIR_MODE = 448;
var FILE_MODE = 384;
var newConnectSecret = () => randomBytes6(32).toString("base64url");
var CONNECT_SECRET = /^[A-Za-z0-9_-]{43}$/;
var fresh = () => ({
  version: 1,
  relayId: randomBytes6(16).toString("hex"),
  sessionSecret: randomBytes6(48).toString("base64url"),
  connectSecret: newConnectSecret(),
  devices: [],
  push: []
});
function isRecord(v) {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}
function parseDeviceRecord(v) {
  if (!isRecord(v)) return null;
  const { id, name, platform, publicKey, host, lastSeen, registeredAt, gen } = v;
  if (typeof id !== "string" || typeof name !== "string" || typeof platform !== "string" || typeof publicKey !== "string") return null;
  if (typeof host !== "boolean" || typeof lastSeen !== "number" || typeof registeredAt !== "number" || typeof gen !== "number") return null;
  const record = { id, name, platform, publicKey, host, lastSeen, registeredAt, gen };
  const offer = parseHostGrant(v.hostGrant);
  return offer ? { ...record, hostGrant: offer } : record;
}
function parseHostGrant(v) {
  if (!isRecord(v)) return void 0;
  const { id, scope, until } = v;
  if (typeof id !== "string" || !/^[A-Za-z0-9_-]{22}$/.test(id) || scope !== "control" || typeof until !== "number") return void 0;
  return { id, scope, until };
}
function parsePushRecord(v) {
  if (!isRecord(v)) return null;
  const { deviceId, platform, token, createdAt } = v;
  if (typeof deviceId !== "string" || platform !== "ios" && platform !== "android" || typeof token !== "string" || typeof createdAt !== "number") return null;
  return { deviceId, platform, token, createdAt };
}
function parseState(raw, path) {
  let v;
  try {
    v = JSON.parse(raw);
  } catch {
    throw new Error(`${path} is not valid JSON; fix or move it away`);
  }
  if (!isRecord(v) || v.version !== 1) throw new Error(`${path} has an unknown format`);
  if (typeof v.relayId !== "string" || !/^[0-9a-f]{32}$/.test(v.relayId)) throw new Error(`${path}: relayId is invalid`);
  if (typeof v.sessionSecret !== "string" || v.sessionSecret.length < MIN_SECRET_CHARS) throw new Error(`${path}: sessionSecret is invalid`);
  if (v.connectSecret !== void 0 && (typeof v.connectSecret !== "string" || !CONNECT_SECRET.test(v.connectSecret))) throw new Error(`${path}: connectSecret is invalid`);
  if (!Array.isArray(v.devices) || !Array.isArray(v.push)) throw new Error(`${path}: devices/push must be arrays`);
  const devices = v.devices.map(parseDeviceRecord);
  const push = v.push.map(parsePushRecord);
  if (devices.some((d) => d === null) || push.some((p) => p === null)) throw new Error(`${path}: a device or push entry is invalid`);
  if (v.hostId !== void 0 && !isUuid(v.hostId)) throw new Error(`${path}: hostId is invalid`);
  const connectSecret = typeof v.connectSecret === "string" ? v.connectSecret : "";
  const base = { version: 1, relayId: v.relayId, sessionSecret: v.sessionSecret, connectSecret, devices, push };
  return typeof v.hostId === "string" ? { ...base, hostId: v.hostId.toLowerCase() } : base;
}
function writeAtomic(path, data) {
  const tmp = `${path}.${process.pid}.${randomBytes6(6).toString("hex")}.tmp`;
  const fd = openSync2(tmp, "wx", FILE_MODE);
  try {
    writeSync2(fd, data);
    fsyncSync2(fd);
  } catch (err) {
    closeSync2(fd);
    try {
      unlinkSync4(tmp);
    } catch {
    }
    throw err;
  }
  closeSync2(fd);
  try {
    renameSync2(tmp, path);
  } catch (err) {
    try {
      unlinkSync4(tmp);
    } catch {
    }
    throw err;
  }
  try {
    const dir = openSync2(join2(path, ".."), "r");
    try {
      fsyncSync2(dir);
    } finally {
      closeSync2(dir);
    }
  } catch {
  }
}
function ensurePrivateDir(dir) {
  mkdirSync(dir, { recursive: true, mode: DIR_MODE });
  if ((statSync(dir).mode & 511) !== DIR_MODE) chmodSync3(dir, DIR_MODE);
}
function openStore(dir) {
  ensurePrivateDir(dir);
  const path = join2(dir, STATE_FILE);
  let state;
  if (existsSync(path)) {
    if ((statSync(path).mode & 511) !== FILE_MODE) chmodSync3(path, FILE_MODE);
    state = parseState(readFileSync2(path, "utf8"), path);
    if (!state.connectSecret) {
      state = { ...state, connectSecret: newConnectSecret() };
      writeAtomic(path, JSON.stringify(state, null, 2));
    }
  } else {
    state = fresh();
    writeAtomic(path, JSON.stringify(state, null, 2));
  }
  return {
    path,
    get: () => state,
    update(fn) {
      const next = fn(state);
      if (next === state) return state;
      writeAtomic(path, JSON.stringify(next, null, 2));
      state = next;
      return state;
    }
  };
}

// selfhost/server.ts
function laneLimits(lane, limits) {
  if (lane !== "tunnel-page") return limits;
  const pool = (spec) => ({ ...spec, global: Math.max(spec.global, spec.perIp * MAX_PENDING_PER_LISTENER) });
  return { ...limits, auth: pool(limits.auth), poll: pool(limits.poll) };
}
function createRelay(opts) {
  const now = opts.now ?? Date.now;
  const limits = opts.rateLimits ?? DEFAULT_RATE_LIMITS;
  const store = opts.store;
  const secret = store.get().sessionSecret;
  const relayId = store.get().relayId;
  const fingerprint = relayFingerprint(relayId);
  const proof = createProofKey(secret, relayId);
  const connectSecret = () => store.get().connectSecret;
  const accountId = `local:${relayId}`;
  const publicAllowlist = [...LOOPBACK_HOSTS, ...opts.publicHosts ?? []];
  const allowlistFor = (via) => via === "tunnel" || via === "host" ? LOOPBACK_HOSTS : publicAllowlist;
  const hub = createHub(store, now, opts.pushEnv ?? {});
  const pairing = createPairing(secret, now, opts.pendingLimits);
  const deviceLimiter = createLimiter(limits.account.perDevice, limits.account.windowMs, now);
  const accountLimiter = createLimiter(limits.account.perAccount, limits.account.windowMs, now);
  const nowSeconds = () => Math.floor(now() / 1e3);
  const account = { id: accountId, login: opts.name, avatarUrl: "" };
  const audit = opts.audit ?? consoleAudit;
  const signIn = async (device, context = {}) => {
    const again = hub.isRegistered(device.id);
    const reg = hub.register(device);
    if (!reg.ok) return { status: reg.status, body: { error: reg.error } };
    audit(again ? "device.re-registered" : "device.registered", { device: device.id, fingerprint: keyFingerprint(device.publicKey), ...context });
    return { status: 200, body: { token: await signToken(secret, accountId, device.id, nowSeconds(), reg.gen), account } };
  };
  const pairCtx = {
    hub,
    pairing,
    name: opts.name,
    secret,
    tls: !!opts.tls,
    signIn,
    audit,
    relayFingerprint: fingerprint,
    connectSecret,
    proof,
    connectNonces: createConnectNonces(secret, now),
    // One set per listener (plus connect-secret tunnel traffic): a flood on one never spends another's.
    budgets: Object.fromEntries(LANES.map((lane) => [lane, createClientBudgets(laneLimits(lane, limits), now)]))
  };
  const relayInfo = { kind: RELAY_KIND, name: opts.name, version: SELFHOST_VERSION, id: relayId, fingerprint, proofKey: proof.publicKey };
  const authenticate = async (req) => {
    const bearer = /^Bearer (\S+)$/.exec(req.headers.authorization ?? "")?.[1];
    const claims = bearer ? await verifyToken(secret, bearer, nowSeconds()) : null;
    if (!claims || claims.acct !== accountId) return { ok: false, status: 401, error: "invalid or expired token" };
    if (!deviceLimiter.hit(claims.dev) || !accountLimiter.hit(claims.acct)) return { ok: false, status: 429, error: "too many requests" };
    const row = hub.row(claims.dev);
    if (!row) return { ok: false, status: 401, error: "device is not registered" };
    if (!tokenCurrent({ iat: claims.iat, gen: claims.gen }, { gen: row.gen, registered_at: row.registeredAt })) {
      return { ok: false, status: 401, error: "token was issued before the device registered" };
    }
    return { ok: true, device: claims.dev };
  };
  const authedRoute = async (req, res, path) => {
    const auth = await authenticate(req);
    if (!auth.ok) return sendError(res, auth.status, auth.error);
    const method = req.method ?? "GET";
    if (path === "/v1/account") {
      if (method !== "DELETE") return sendError(res, 405, "method not allowed");
      return sendError(res, 403, "on a PandaOS relay the account is deleted on the server: sudo panda-connect delete-account --yes");
    }
    if (path === "/v1/connect") return sendError(res, 426, "WebSocket upgrade required");
    if (path === "/v1/token") {
      if (method !== "POST") return sendError(res, 405, "method not allowed");
      const gen = hub.row(auth.device)?.gen;
      return sendJson(res, 200, { token: await signToken(secret, accountId, auth.device, nowSeconds(), gen) });
    }
    if (path === "/v1/push/devices") {
      if (method !== "POST") return sendError(res, 405, "method not allowed");
      if (!isJsonContentType(req)) return sendError(res, 415, "Content-Type must be application/json");
      const read = await readJson(req, MAX_AUTH_BODY_BYTES);
      if (read === "too-large") return sendError(res, 413, "request too large", { connection: "close" });
      const body = read === "invalid" ? null : read.value;
      if (typeof body !== "object" || body === null) return sendError(res, 400, "body must be an object");
      const error = hub.pushRegister(auth.device, body);
      return error ? sendError(res, 400, error) : sendJson(res, 200, { ok: true });
    }
    if (path === "/v1/devices" && method === "GET") return sendJson(res, 200, { devices: hub.listDevices() });
    const id = /^\/v1\/devices\/([^/]+)$/.exec(path)?.[1];
    if (id && method === "DELETE") {
      let target = "";
      try {
        target = decodeURIComponent(id).toLowerCase();
      } catch {
      }
      if (!isUuid(target)) return sendError(res, 400, "device id must be a UUID");
      if (target !== auth.device) return sendError(res, 403, `a device can only remove itself here; remove other devices on the server: sudo panda-connect revoke ${target}`);
      const publicKey = hub.row(target)?.publicKey;
      const out = hub.revoke(target);
      if (out === "bad-id") return sendError(res, 400, "device id must be a UUID");
      if (out === "not-found") return sendError(res, 404, "device not found");
      audit("device.revoked", { device: target, ...publicKey ? { fingerprint: keyFingerprint(publicKey) } : {}, by: "device" });
      return sendJson(res, 200, { ok: true });
    }
    const known = id || path === "/v1/devices";
    return sendError(res, known ? 405 : 404, known ? "method not allowed" : "not found");
  };
  const attestCtx = { proof, publicKeyOf: (device) => hub.row(device)?.publicKey };
  const hostRoute = async (req, res, path) => {
    const method = req.method ?? "GET";
    if (path === "/v1/relay") return method === "GET" ? sendJson(res, 200, relayInfo) : sendError(res, 405, "method not allowed");
    if (path === ATTEST_PATH) {
      if (method !== "POST") return sendError(res, 405, "method not allowed");
      const auth = await authenticate(req);
      if (!auth.ok) return sendError(res, auth.status, auth.error);
      return attest(attestCtx, auth.device, req, res);
    }
    if (path === "/connect" || path.startsWith("/v1/pair/") || path.startsWith("/v1/auth/")) {
      return sendError(res, 404, "pairing is not served on the host socket");
    }
    if (!isKnownRoute(path)) return sendError(res, 404, "not found");
    return authedRoute(req, res, path);
  };
  const route = async (via, req, res) => {
    if (!hostAllowed(req.headers.host, allowlistFor(via))) return sendError(res, 403, "host not allowed");
    const url = new URL(req.url ?? "/", "http://relay.invalid");
    const path = url.pathname;
    if (via === "host") return hostRoute(req, res, path);
    const method = req.method ?? "GET";
    const only = (m, handler) => method === m ? handler() : sendError(res, 405, "method not allowed");
    if (path === "/v1/relay") return void only("GET", () => sendJson(res, 200, relayInfo));
    if (path === "/v1/pair/nonce") return void only("POST", () => pairNonce(pairCtx, via, req, res));
    if (path === "/v1/pair/start") return void await only("POST", () => pairStart(pairCtx, via, req, res));
    if (path === "/v1/pair/cancel") return void await only("POST", () => pairCancel(pairCtx, via, req, res));
    if (path === "/v1/auth/pair") return void await only("POST", () => authPair(pairCtx, via, req, res));
    if (path === "/v1/auth/code") return void await only("POST", () => authCode(pairCtx, via, req, res));
    if (path === "/connect") {
      if (method === "GET") return connectPage(pairCtx, via, req, res, url);
      if (method === "POST") return connectSubmit(pairCtx, via, req, res);
      return sendError(res, 405, "method not allowed");
    }
    if (!isKnownRoute(path)) return sendError(res, 404, "not found");
    return authedRoute(req, res, path);
  };
  const wss = new import_websocket_server.default({ noServer: true, maxPayload: MAX_WS_PAYLOAD_BYTES });
  const refuseUpgrade = (socket, status, error) => {
    const body = JSON.stringify({ error });
    socket.end(`HTTP/1.1 ${status} ${STATUS_CODES[status] ?? ""}\r
content-type: application/json\r
content-length: ${Buffer.byteLength(body)}\r
connection: close\r
\r
${body}`);
  };
  const upgrade = async (via, req, socket, head) => {
    socket.on("error", () => socket.destroy());
    if (!hostAllowed(req.headers.host, allowlistFor(via))) return refuseUpgrade(socket, 403, "host not allowed");
    const url = new URL(req.url ?? "/", "http://relay.invalid");
    if (url.pathname !== "/v1/connect") return refuseUpgrade(socket, 404, "not found");
    const auth = await authenticate(req);
    if (!auth.ok) return refuseUpgrade(socket, auth.status, auth.error);
    if (req.headers.upgrade?.toLowerCase() !== "websocket") return refuseUpgrade(socket, 426, "WebSocket upgrade required");
    const hostParam = url.searchParams.get("host");
    const host = hostParam === "1" ? true : hostParam === "0" ? false : null;
    wss.handleUpgrade(req, socket, head, (ws) => {
      if (!hub.row(auth.device)) return ws.close(4001, "revoked");
      hub.join(ws, auth.device, host);
    });
  };
  const onError = (res) => (err) => {
    console.error(`relay: request failed: ${err instanceof Error ? err.stack ?? err.message : String(err)}`);
    if (!res.headersSent) sendError(res, 500, "server error");
    else res.destroy();
  };
  const makeServer = (via) => {
    const handler = (req, res) => {
      route(via, req, res).catch(onError(res));
    };
    const tls = via === "tcp" ? opts.tls : void 0;
    const srv = tls ? createHttpsServer({ cert: tls.cert, key: tls.key }, handler) : createHttpServer(handler);
    srv.requestTimeout = HTTP_REQUEST_TIMEOUT_MS;
    srv.headersTimeout = HTTP_REQUEST_TIMEOUT_MS;
    srv.on("upgrade", (req, socket, head) => {
      upgrade(via, req, socket, head).catch((err) => {
        console.error(`relay: upgrade failed: ${err instanceof Error ? err.message : String(err)}`);
        socket.destroy();
      });
    });
    srv.on("clientError", (_err, socket) => {
      if (socket.writable) socket.end("HTTP/1.1 400 Bad Request\r\nconnection: close\r\n\r\n");
      else socket.destroy();
    });
    return srv;
  };
  const server = makeServer("tcp");
  let unixServers = [];
  const listenSocket = async (via, path, gid) => {
    if (unixServers.some((u) => u.path === path)) throw new Error(`already listening on ${path}`);
    const srv = makeServer(via);
    await listenUnix(srv, path, SHARED_SOCKET_MODE, gid);
    unixServers = [...unixServers, { server: srv, path }];
  };
  const closeServer = (srv) => new Promise((resolve) => {
    if (!srv.listening) return resolve();
    srv.close(() => resolve());
    srv.closeAllConnections();
  });
  const sweep = setInterval(() => hub.sweep(), opts.reapIntervalMs ?? REAP_INTERVAL_MS);
  sweep.unref();
  return {
    server,
    hub,
    pairing,
    relayId,
    fingerprint,
    proof,
    get connectSecret() {
      return connectSecret();
    },
    rotateConnectSecret() {
      store.update((s) => ({ ...s, connectSecret: newConnectSecret() }));
      const deniedRequests = pairing.denyWhere((r) => r.codeless);
      const droppedApproved = pairing.dropApprovedWhere((r) => r.codeless || r.hostGrant);
      const clearedOffers = hub.clearHostGrants();
      audit("connect-secret.rotated", { by: "admin", deniedRequests, droppedApproved, clearedOffers });
      return { connectSecret: connectSecret(), deniedRequests, droppedApproved, clearedOffers };
    },
    signIn,
    audit,
    accountId,
    name: opts.name,
    now,
    listen: (port, host) => new Promise((resolve, reject) => {
      server.once("error", reject);
      server.listen(port, host, () => {
        server.off("error", reject);
        resolve(server.address());
      });
    }),
    listenTunnel: (path, gid) => listenSocket("tunnel", path, gid),
    listenProxy: (path, gid) => listenSocket("proxy", path, gid),
    listenHost: (path, gid) => listenSocket("host", path, gid),
    close: async () => {
      clearInterval(sweep);
      hub.closeAll(1001, "relay shutting down");
      for (const ws of wss.clients) ws.terminate();
      wss.close();
      await Promise.all([server, ...unixServers.map((u) => u.server)].map(closeServer));
      for (const u of unixServers) {
        try {
          unlinkSync5(u.path);
        } catch {
        }
      }
    }
  };
}

// selfhost/main.ts
async function serve(o) {
  const store = openStore(o.stateDir);
  const tls = o.tlsCert && o.tlsKey ? { cert: readFileSync3(o.tlsCert), key: readFileSync3(o.tlsKey) } : void 0;
  const relay = createRelay({
    store,
    name: o.name,
    publicHosts: o.publicHosts,
    tls,
    pushEnv: {
      APNS_KEY: process.env.APNS_KEY,
      APNS_KEY_ID: process.env.APNS_KEY_ID,
      APNS_TEAM_ID: process.env.APNS_TEAM_ID,
      APNS_TOPIC: process.env.APNS_TOPIC,
      FCM_SERVICE_ACCOUNT: process.env.FCM_SERVICE_ACCOUNT,
      FCM_PROJECT_ID: process.env.FCM_PROJECT_ID
    }
  });
  const tunnelGid = o.tunnelGroup ? resolveGroupId(o.tunnelGroup) : void 0;
  const proxyGid = o.proxyGroup ? resolveGroupId(o.proxyGroup) : void 0;
  const hostGid = o.hostGroup ? resolveGroupId(o.hostGroup) : void 0;
  if (o.idFile) writeIdFile(o.idFile, relay.relayId, tunnelGid);
  const secretFile = o.secretFile;
  if (secretFile) writeSecretFile(secretFile, relay.connectSecret, tunnelGid);
  const admin = await startAdminSocket(relay, o.adminSocket, {
    connectSecretRotated: secretFile ? (secret) => writeSecretFile(secretFile, secret, tunnelGid) : void 0
  });
  if (o.tunnelSocket) await relay.listenTunnel(o.tunnelSocket, tunnelGid);
  if (o.proxySocket) await relay.listenProxy(o.proxySocket, proxyGid);
  if (o.hostSocket) await relay.listenHost(o.hostSocket, hostGid);
  const addr = await relay.listen(o.port, o.host);
  const scheme = tls ? "https" : "http";
  const shown = addr.family === "IPv6" ? `[${addr.address}]` : addr.address;
  console.log(`pandaos-relay ${SELFHOST_VERSION} "${o.name}" listening on ${scheme}://${shown}:${addr.port}`);
  console.log(`relay id ${relay.relayId}; id label ${relay.fingerprint}${o.idFile ? `; id file ${o.idFile}` : ""}${o.secretFile ? `; secret file ${o.secretFile}` : ""}`);
  if (o.tunnelSocket) {
    console.log(`SSH tunnel socket ${o.tunnelSocket}${o.tunnelGroup ? ` (group ${o.tunnelGroup})` : ""}: ${o.secretFile ? "requests started there with the connect secret are approved without a code" : "no --secret-file, so approval there needs a code too"}`);
  }
  if (o.proxySocket) console.log(`proxy socket ${o.proxySocket}${o.proxyGroup ? ` (group ${o.proxyGroup})` : ""}: X-Forwarded-For trusted`);
  if (o.hostSocket) console.log(`host socket ${o.hostSocket}${o.hostGroup ? ` (group ${o.hostGroup})` : ""}: this server's PandaCode host, no pairing`);
  console.log(`state ${store.path}; admin socket ${o.adminSocket}; accepted hosts: localhost, 127.0.0.1, [::1]${o.publicHosts.map((h) => `, ${h}`).join("")}`);
  if (!tls && !isLoopback(addr.address)) {
    console.warn("warning: plain HTTP on a non-loopback address. Put a TLS proxy in front (on loopback) or use an SSH tunnel.");
  }
  let stopping = false;
  const stop = async (signal) => {
    if (stopping) return;
    stopping = true;
    console.log(`${signal}: shutting down`);
    await Promise.allSettled([relay.close(), closeAdminSocket(admin, o.adminSocket)]);
    process.exit(0);
  };
  process.on("SIGINT", () => void stop("SIGINT"));
  process.on("SIGTERM", () => void stop("SIGTERM"));
}
function adminCommand(o) {
  if (o.command === "revoke" || o.command === "deny" || o.command === "approve-code") return { cmd: o.command, id: o.id ?? "" };
  if (o.command === "approve") return { cmd: "approve", id: o.id ?? "", grant: o.grant ?? "none" };
  if (o.command === "sign-in-host") {
    let device;
    try {
      device = JSON.parse(o.id ?? "");
    } catch {
      throw new Error('sign-in-host needs the device as JSON: {"id","name","platform","publicKey"}');
    }
    return { cmd: "sign-in-host", device };
  }
  return { cmd: o.command };
}
async function main(argv) {
  const o = parseOptions(argv, process.env);
  if (o.mode === "help") return console.log(USAGE);
  if (o.mode === "version") return console.log(SELFHOST_VERSION);
  if (o.mode === "serve") return serve(o);
  const command = adminCommand(o);
  let reply;
  try {
    reply = await adminRequest(o.adminSocket, command);
  } catch (err) {
    const code = err.code;
    if (code === "EACCES") throw new Error(`permission denied on ${o.adminSocket}; run with sudo`);
    if (code === "ENOENT" || code === "ECONNREFUSED") throw new Error(`the relay is not running (no admin socket at ${o.adminSocket})`);
    throw err;
  }
  printAdmin(o, reply);
}
main(process.argv.slice(2)).catch((err) => {
  console.error(`pandaos-relay: ${err instanceof Error ? err.message : String(err)}`);
  process.exit(1);
});
