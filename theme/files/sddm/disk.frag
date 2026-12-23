#version 440
// Lights the accretion disk. Where each pixel's light left the disk was traced
// beforehand (theme/render/blackhole.py) and comes in as maps, two for each of
// the two times it can cross the disk. All that's left to do here is to move
// the clouds and color them, so this is cheap even without a graphics card.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float phase;      // 0..1, one seamless cycle of the clouds
    float kelvin;     // temperature of the hottest gas
    float level;      // brightness, for fading in
};
layout(binding = 1) uniform sampler2D r0;   // radius (high, low byte), color shift
layout(binding = 2) uniform sampler2D a0;   // angle (high, low byte), hit
layout(binding = 3) uniform sampler2D r1;
layout(binding = 4) uniform sampler2D a1;
layout(binding = 5) uniform sampler2D clouds;
layout(binding = 6) uniform sampler2D heat; // blackbody colors, 800 K to 40000 K
layout(binding = 7) uniform sampler2D back; // stars and glow

const float R_IN = 6.0, R_OUT = 21.0, LOOPS = 1.25, EXPOSURE = 2.6;
const float PEAK = 0.1272600;               // makes the hottest point 1

float two(vec2 bytes) { return (bytes.x * 255.0 * 256.0 + bytes.y * 255.0) / 65535.0; }

float cloud(float angle, float row) {
    return texture(clouds, vec2((fract(angle) * 1024.0 + 0.5) / 1025.0, row)).r;
}

// Adds one crossing's light behind what is already there.
void cross_disk(vec3 rm, vec3 am, inout vec3 light, inout float clear) {
    if (am.b < 0.5) return;
    float t = two(rm.rg), angle = two(am.rg);
    float r = mix(R_IN, R_OUT, t), shift = rm.b * 2.0;
    float turn = LOOPS * pow(R_IN / r, 1.5);
    float p1 = fract(phase), p2 = fract(phase + 0.5);
    float dens = cloud(angle - turn * (p1 - 0.5), t) * (1.0 - abs(2.0 * p1 - 1.0))
               + cloud(angle + 0.185 - turn * (p2 - 0.5), t) * (1.0 - abs(2.0 * p2 - 1.0));
    float temp = pow(r, -0.75) * pow(max(1.0 - sqrt(R_IN / r), 0.0), 0.25) / PEAK * shift;
    float edge = pow(clamp((R_OUT - r) / 7.0, 0.0, 1.0), 1.5);
    float glow = pow(temp, 4.0) * (0.05 + 2.0 * dens * dens * dens) * edge * EXPOSURE;
    float cover = clamp(edge * (0.35 + 1.1 * dens) * 1.3, 0.0, 1.0) * clamp((r - R_IN) / 0.5, 0.0, 1.0);
    vec3 color = texture(heat, vec2(log(max(temp * kelvin, 800.0) / 800.0) / log(50.0), 0.5)).rgb;
    light += color * color * glow * clear;
    clear *= 1.0 - cover;
}

void main() {
    vec3 light = vec3(0.0);
    float clear = 1.0;
    cross_disk(texture(r0, qt_TexCoord0).rgb, texture(a0, qt_TexCoord0).rgb, light, clear);
    cross_disk(texture(r1, qt_TexCoord0).rgb, texture(a1, qt_TexCoord0).rgb, light, clear);
    // The same squeeze as to_srgb() in blackhole.py.
    float peak = max(light.r, max(light.g, light.b));
    vec3 x = light * (1.0 - exp(-peak)) / max(peak, 1e-6);
    x += clamp(peak - 1.2, 0.0, 6.0) / 6.0 * 0.35 * (1.0 - x);
    x = pow(clamp(x, 0.0, 1.0), vec3(1.0 / 2.2));
    vec3 sky = texture(back, qt_TexCoord0).rgb * mix(0.35, 1.0, clear);
    vec3 c = (1.0 - (1.0 - x) * (1.0 - sky)) * level;
    fragColor = vec4(c, 1.0) * qt_Opacity;
}
