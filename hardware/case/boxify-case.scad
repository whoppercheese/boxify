// boxify case – parametric, for a single-nozzle FDM printer (bed >= 180 x 120 mm).
//
// Reference build: Raspberry Pi 3B + HiFiBerry MiniAmp, 2 small full-range drivers,
// USB RFID reader (desktop type, ~104 x 68 x 12 mm), power bank (~140 x 70 x 16 mm).
//
// Layout (front = speakers):
//   floor  : power bank lying flat at the back (heaviest part lowest -> stable)
//   deck   : plate on 5 pillars above the power bank, carries the Pi
//   top    : RFID reader directly under a 2 mm top skin, card outline grooved in
//   front  : two drivers behind slot grilles
//
// Parts (render one at a time with -D part="..."):
//   "assembly"  preview with dummy components (default)
//   "shell"     top + walls, in print orientation (top face on the bed, no supports)
//   "bottom"    bottom plate with pillars and power-bank cradle
//   "deck"      Pi carrier plate
//   "clamp"     reader clamp bar
//   "spkring"   speaker retaining ring (print 2)
//
// Screws: M3 x 8 countersunk (bottom, 4x) into M3 heat-set inserts (or self-tapping),
//         M2.5 self-tapping (Pi, deck, clamp, rings).
// All sizes in mm.

part = "assembly";

/* [Case] */
wall    = 2.6;   // side walls
top_t   = 2.0;   // top skin over the reader (125 kHz reads fine through 2–4 mm)
bot_t   = 3.0;   // bottom plate
R       = 12;    // corner radius (vertical edges)
C       = 2.5;   // 45° chamfer on top/bottom edges (printable without support)
clr     = 0.3;   // fit clearance

/* [Power bank] */
bank    = [140, 70, 16];  // length (x), width (y), thickness (z)
bank_gap_l = 6;           // free space at the left end (pillars)
plug_zone  = 23;          // free space at the port end (right) for plugs/angled cables
// battery-level window in the right wall (LEDs at the port end); y/z relative to the bank
led_win    = true;
led_win_y  = 35;          // centre of window along the bank width
led_win_w  = 26;
// charge socket (panel-mount USB extension) in the right wall
chg_hole   = [12.5, 6.5];  // w x h (USB-C panel mount ~ 12 x 6.5, USB-A female ~ 14 x 7.5)
chg_y      = 18;           // socket centre, measured from the front edge of the bank

/* [Speakers] */
spk_d    = 50;    // driver outer diameter
spk_dep  = 28;    // driver depth incl. magnet
spk_dx   = 41;    // offset of each driver from the centre
spk_grille_d = 42;
slot_w   = 2.4;   // grille slot width (small enough for fingers)
slot_p   = 4.8;   // slot pitch

/* [Pi] */
pi       = [85, 56, 1.6];
pi_holes = [[3.5,3.5],[61.5,3.5],[3.5,52.5],[61.5,52.5]];
pi_stack = 21;    // board top to highest part (MiniAmp on the GPIO header)
pi_standoff = 5;
deck_t   = 2.5;
sd_slot  = true;  // slot in the left wall to swap the SD card without opening

/* [Reader] */
reader   = [104, 68, 12];
card     = [85.6, 54];

/* [Buttons, later] */
buttons  = 0;     // 0 = none; 1..3 arcade buttons on the top right
btn_d    = 24.2;  // 24 mm arcade button hole

/* [Text] */
label    = "boxify";

$fn = 64;

// ---------- derived ----------
W = 2*wall + bank_gap_l + bank[0] + plug_zone;
bank_front = spk_dep + wall + 7.8;        // y of the bank front edge
D = bank_front + bank[1] + 1 + wall;
bank_x0 = wall + bank_gap_l;
bank_z0 = bot_t + 0.5;
pillar_h = bank_z0 + bank[2] + 1.0;      // top of pillars = underside of deck
deck_z  = pillar_h;
pi_x0   = wall + 3;
pi_y0   = bank_front + 1.5;
pi_z0   = deck_z + deck_t + pi_standoff;
reader_z0_min = pi_z0 + pi[2] + pi_stack + 1.5;
H = reader_z0_min + reader[2] + top_t;   // outer height
reader_x0 = pi_x0 + 4;
reader_y0 = D - wall - 1.5 - reader[1];
reader_z0 = H - top_t - reader[2];
spk_z   = bot_t + 1 + spk_d/2 + 3;        // driver centre height
boss_d  = 9;
boss_in = wall + boss_d/2 - 0.5;          // corner boss centre inset

pillars = [
  [wall + 3.2,          bank_front - 3.2],
  [wall + 3.2,          D - wall - 4],
  [W/2,                 bank_front - 3.2],
  [W - wall - plug_zone/2, bank_front - 3.2],
  [W - wall - plug_zone/2, D - wall - 6],
];
corners = [[boss_in, boss_in], [W-boss_in, boss_in], [boss_in, D-boss_in], [W-boss_in, D-boss_in]];
clamp_bosses = [[reader_x0 - 4.5, reader_y0 + reader[1]/2], [reader_x0 + reader[0] + 4.5, reader_y0 + reader[1]/2]];
btn_pos = buttons < 1 ? [] : [for (i=[0:buttons-1]) [W - wall - plug_zone/2 - 6, reader_y0 + reader[1]/2 + (i-(buttons-1)/2)*32]];

echo(str("boxify case outer size: ", W, " x ", D, " x ", H, " mm"));

// ---------- helpers ----------
module rrect(w, d, r) { // 2D rounded rectangle, origin at corner
  r2 = min(r, w/2, d/2);
  translate([r2, r2]) offset(r=r2) square([w-2*r2, d-2*r2]);
}
module rbox(w, d, h, r, c) { // rounded, chamfered box
  hull() {
    linear_extrude(c, scale=1) offset(delta=0) translate([c,c]) rrect(w-2*c, d-2*c, r-c);
    translate([0,0,c]) linear_extrude(h-2*c) rrect(w, d, r);
    translate([0,0,h-c]) linear_extrude(c) translate([c,c]) rrect(w-2*c, d-2*c, r-c);
  }
}
module boss(h, d=7, hole=2.2) {
  difference() { cylinder(d=d, h=h); translate([0,0,-1]) cylinder(d=hole, h=h+2, $fn=24); }
}
module slots_in_circle(dia, w, p, depth) { // vertical slots clipped to a circle
  n = floor(dia / p);
  intersection() {
    cylinder(d=dia, h=depth);
    for (i=[0:n]) {
      x = -dia/2 + (dia - n*p)/2 + i*p;
      hh = 2*sqrt(max(0, (dia/2)*(dia/2) - x*x)) - 2*w;
      if (hh > w) translate([x, 0, 0]) hull() {
        translate([0,  hh/2-w/2, 0]) cylinder(d=w, h=depth, $fn=16);
        translate([0, -hh/2+w/2, 0]) cylinder(d=w, h=depth, $fn=16);
      }
    }
  }
}

// ---------- shell ----------
module shell() {
  difference() {
    union() {
      difference() {
        rbox(W, D, H, R, C);
        translate([wall, wall, -1]) linear_extrude(H - top_t + 1) rrect(W-2*wall, D-2*wall, R-wall);
      }
      // corner bosses for the bottom screws (full height = stiff box)
      for (p = corners) translate([p[0], p[1], bot_t]) cylinder(d=boss_d, h=H - top_t - bot_t + 0.01);
      // speaker collars + clamp bosses on the inside of the front wall
      for (s=[-1,1]) translate([W/2 + s*spk_dx, wall - 0.01, spk_z]) rotate([-90,0,0]) {
        difference() { cylinder(d=spk_d + 5, h=3); translate([0,0,-1]) cylinder(d=spk_d + 2*clr, h=5); }
        for (a=[45, 135, 225, 315]) rotate([0,0,a]) translate([spk_d/2 + 5, 0, 0]) cylinder(d=7, h=6, $fn=6);
      }
      // reader pocket ribs hanging from the top
      translate([reader_x0 - clr - 1.6, reader_y0 - clr - 1.6, reader_z0 + 4])
        difference() {
          cube([reader[0] + 2*clr + 3.2, reader[1] + 2*clr + 3.2, reader[2] - 4 + 0.01]);
          translate([1.6, 1.6, -1]) cube([reader[0] + 2*clr, reader[1] + 2*clr, reader[2] + 2]);
          // gaps for the cable and to save material
          translate([10, -1, -1]) cube([reader[0] - 20, reader[1] + 10, reader[2] + 2]);
          translate([-1, 10, -1]) cube([reader[0] + 10, reader[1] - 20, reader[2] + 2]);
        }
      // clamp bosses
      for (p = clamp_bosses) translate([p[0], p[1], reader_z0 - 3]) cylinder(d=7, h=reader[2] + 3 + 0.01);
    }
    // bottom screw holes (heat-set insert M3: 4.0 mm, 6 mm deep; self-tapping: use 2.6)
    for (p = corners) translate([p[0], p[1], bot_t - 1]) cylinder(d=4.0, h=8, $fn=24);
    for (p = clamp_bosses) translate([p[0], p[1], reader_z0 - 4]) cylinder(d=2.2, h=10, $fn=24);
    for (s=[-1,1]) translate([W/2 + s*spk_dx, wall + 0.5, spk_z]) rotate([-90,0,0])
      for (a=[45, 135, 225, 315]) rotate([0,0,a]) translate([spk_d/2 + 5, 0, 0]) cylinder(d=2.2, h=10, $fn=16);
    // speaker grilles
    for (s=[-1,1]) translate([W/2 + s*spk_dx, -1, spk_z]) rotate([-90,0,0]) slots_in_circle(spk_grille_d, slot_w, slot_p, wall + 2);
    // card outline + centre mark, 0.6 mm grooves in the top
    cx = reader_x0 + reader[0]/2; cy = reader_y0 + reader[1]/2;
    translate([cx - card[0]/2, cy - card[1]/2, H - 0.6]) linear_extrude(1)
      difference() { rrect(card[0], card[1], 3.2); translate([1.2,1.2]) rrect(card[0]-2.4, card[1]-2.4, 2); }
    translate([cx, cy, H - 0.6]) linear_extrude(1) note2d(22);
    // label on the top front band
    translate([W/2, (bank_front - 4)/2 + 1, H - 0.7]) linear_extrude(1)
      text(label, size=9, font="Liberation Sans:style=Bold", halign="center", valign="center");
    // buttons (later)
    for (p = btn_pos) translate([p[0], p[1], H - top_t - 1]) cylinder(d=btn_d, h=top_t + 2);
    // right wall: charge socket and battery window
    translate([W - wall - 1, bank_front + chg_y - chg_hole[0]/2, bank_z0 + bank[2]/2 - chg_hole[1]/2])
      rotate([90,0,90]) linear_extrude(wall + 2) rrect(chg_hole[0], chg_hole[1], 1.5);
    if (led_win) for (i=[0:2]) translate([W - wall - 1, bank_front + led_win_y - led_win_w/2, bank_z0 + 2.5 + i*4.2])
      rotate([90,0,90]) linear_extrude(wall + 2) rrect(led_win_w, 2.4, 1.2);
    // left wall: SD card slot
    if (sd_slot) translate([-1, pi_y0 + 28 - 8, pi_z0 - 4.5]) cube([wall + 2, 16, 5.5]);
    // back wall vents behind the Pi
    for (i=[0:7]) translate([pi_x0 + 14 + i*7, D - wall - 1, pi_z0 + 2]) cube([2.4, wall + 2, 13]);
  }
}
module note2d(s) { // simple music note, grooved
  translate([-s*0.15, -s*0.35]) circle(d=s*0.42);
  translate([s*0.03, -s*0.35]) square([s*0.1, s*0.75]);
  translate([s*0.03, s*0.3]) polygon([[0,0],[s*0.32,-s*0.18],[s*0.32,-s*0.05],[0,s*0.1]]);
}

// ---------- bottom plate ----------
module bottom() {
  difference() {
    union() {
      translate([wall + clr, wall + clr, 0]) linear_extrude(bot_t) rrect(W - 2*wall - 2*clr, D - 2*wall - 2*clr, R - wall);
      // pillars for the deck
      for (p = pillars) translate([p[0], p[1], 0]) boss(pillar_h, 6.4, 2.2);
      // power bank cradle: low rails on three sides, open at the port end
      translate([bank_x0 - clr - 2, bank_front - clr - 2, bot_t - 0.01]) difference() {
        cube([bank[0] + 2*clr + 2, bank[1] + 2*clr + 4, 5]);
        translate([2, 2, -1]) cube([bank[0] + 2*clr + 5, bank[1] + 2*clr, 7]);
        translate([25, -1, -1]) cube([bank[0] - 50, bank[1] + 10, 7]);
      }
    }
    // countersunk M3 holes under the corner bosses
    for (p = corners) translate([p[0], p[1], -0.01]) { cylinder(d=3.4, h=bot_t + 1, $fn=24); cylinder(d1=6.6, d2=3.4, h=1.7, $fn=24); }
    // recesses for 10 mm rubber feet
    for (p = corners) translate([p[0] + (p[0] < W/2 ? 12 : -12), p[1] + (p[1] < D/2 ? 6 : -6), -0.01]) cylinder(d=10.5, h=1.0);  // feet
    // speaker vent / bass port slots under the drivers
    for (s=[-1,1]) for (i=[-2:2]) translate([W/2 + s*spk_dx + i*5 - 1.2, wall + 8, -1]) cube([2.4, 14, bot_t + 2]);
  }
}

// ---------- deck (Pi carrier) ----------
module deck() {
  dx0 = wall + clr + 0.5; dy0 = bank_front - 7.5; dw = W - 2*dx0; dd = D - wall - clr - 0.5 - dy0;
  difference() {
    union() {
      translate([dx0, dy0, deck_z]) linear_extrude(deck_t) rrect(dw, dd, 4);
      for (h = pi_holes) translate([pi_x0 + h[0], pi_y0 + h[1], deck_z + deck_t - 0.01]) boss(pi_standoff, 6, 2.2);
    }
    for (p = pillars) translate([p[0], p[1], deck_z - 1]) cylinder(d=2.8, h=deck_t + 2, $fn=24);
    for (p = pillars) translate([p[0], p[1], deck_z + deck_t - 1.4]) cylinder(d1=2.8, d2=5.8, h=1.41, $fn=24);
    // big cutouts: cable pass-through and less weight
    translate([pi_x0 + 12, pi_y0 + 12, deck_z - 1]) linear_extrude(deck_t + 2) rrect(38, 32, 4);
    translate([W - wall - plug_zone - 14, dy0 + 8, deck_z - 1]) linear_extrude(deck_t + 2) rrect(22, dd - 16, 4);
    for (h = pi_holes) translate([pi_x0 + h[0], pi_y0 + h[1], deck_z - 1]) cylinder(d=2.2, h=20, $fn=16);
  }
}

// ---------- small parts ----------
module clamp() {
  l = clamp_bosses[1][0] - clamp_bosses[0][0];
  difference() {
    hull() { cylinder(d=9, h=3); translate([l, 0, 0]) cylinder(d=9, h=3); }
    for (x=[0, l]) translate([x, 0, -1]) cylinder(d=2.8, h=5, $fn=24);
  }
}
module spkring() {
  difference() {
    union() {
      cylinder(d=spk_d + 3, h=2.4);
      for (a=[45, 135, 225, 315]) rotate([0,0,a]) hull() { translate([spk_d/2 + 5, 0, 0]) cylinder(d=8, h=2.4); cylinder(d=12, h=2.4); }
    }
    translate([0,0,-1]) cylinder(d=spk_d - 8, h=5);
    for (a=[45, 135, 225, 315]) rotate([0,0,a]) translate([spk_d/2 + 5, 0, -1]) cylinder(d=2.8, h=5, $fn=16);
  }
}

// ---------- dummies for the preview ----------
module dummies() {
  color("#3a7bd5") translate([bank_x0, bank_front, bank_z0]) cube(bank);
  color("#1e8c3a") translate([pi_x0, pi_y0, pi_z0]) cube(pi);
  color("#222") translate([pi_x0 + 85 - 17, pi_y0 + 2, pi_z0 + pi[2]]) cube([19, 53, 16]); // USB/LAN
  color("#c33") translate([pi_x0 + 7, pi_y0 + 26, pi_z0 + pi[2] + 11]) cube([65, 30, 1.6]);  // MiniAmp
  color("#eee") translate([reader_x0, reader_y0, reader_z0]) cube(reader);
  for (s=[-1,1]) color("#444") translate([W/2 + s*spk_dx, wall + 3, spk_z]) rotate([-90,0,0]) {
    cylinder(d1=spk_d, d2=spk_d*0.6, h=spk_dep*0.5); cylinder(d=spk_d*0.6, h=spk_dep - 3);
  }
}

// ---------- output ----------
if (part == "assembly") {
  color("#f2b134", 0.55) shell();
  color("#5bbfb5") bottom();
  color("#e8e2d0") deck();
  dummies();
}
if (part == "shell")   translate([0, D, H]) rotate([180, 0, 0]) shell();      // top on the bed
if (part == "bottom")  bottom();
if (part == "deck")    translate([0, 0, -deck_z]) deck();
if (part == "clamp")   clamp();
if (part == "spkring") spkring();
if (part == "cutaway") { // section through the right driver, viewed from the right
  difference() {
    union() { color("#f2b134") shell(); color("#5bbfb5") bottom(); color("#e8e2d0") deck(); dummies(); }
    translate([W/2 + spk_dx, -10, -10]) cube([W, D + 20, H + 20]);
  }
}
if (part == "open") { // assembly without the shell
  color("#5bbfb5") bottom(); color("#e8e2d0") deck(); dummies();
  color("#f2b134") for (s=[-1,1]) translate([W/2 + s*spk_dx, wall + 3, spk_z]) rotate([90,0,0]) translate([0,0,-3]) spkring();
}
