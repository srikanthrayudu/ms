/**
 * Swiftride High-Performance Uber/Ola-Grade Map Engine
 * Provides realistic 3D-styled vehicle markers with projector headlights,
 * heading bearing rotation, dual-layer glowing traffic flow polylines,
 * pulsing beacon speech bubbles, 3D perspective tilt, and ambient fleet simulation.
 */

(function (window) {
  'use strict';

  var UberMap = {};

  // Tile layer URL: CartoDB Dark Matter for ultra-sleek black luxury contrast
  UberMap.TILE_URL = 'https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png';
  UberMap.TILE_ATTR = '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors &copy; <a href="https://carto.com/attributions">CARTO</a>';

  /**
   * Initialize a Leaflet map with standard Uber-tier configuration
   */
  UberMap.init = function (elemId, center, zoom) {
    zoom = zoom || 14;
    var map = L.map(elemId, {
      zoomControl: true,
      attributionControl: false
    }).setView(center, zoom);

    var tileUrl = UberMap.TILE_URL;
    if (window.CARTO_API_KEY) {
      tileUrl += '?key=' + encodeURIComponent(window.CARTO_API_KEY);
    }

    L.tileLayer(tileUrl, {
      maxZoom: 19,
      subdomains: 'abcd',
      attribution: UberMap.TILE_ATTR
    }).addTo(map);

    return map;
  };

  /**
   * Calculate bearing between two GPS coordinates
   */
  UberMap.calculateBearing = function (lat1, lng1, lat2, lng2) {
    var dLng = (lng2 - lng1) * Math.PI / 180;
    var rLat1 = lat1 * Math.PI / 180;
    var rLat2 = lat2 * Math.PI / 180;
    var y = Math.sin(dLng) * Math.cos(rLat2);
    var x = Math.cos(rLat1) * Math.sin(rLat2) -
            Math.sin(rLat1) * Math.cos(rLat2) * Math.cos(dLng);
    var brng = Math.atan2(y, x) * 180 / Math.PI;
    return (brng + 360) % 360;
  };

  /**
   * Create an Uber-style Pickup Marker with Concentric Radar Beacon & Speech Bubble
   */
  UberMap.createPickupMarker = function (latLng, label) {
    label = label || 'PICKUP LOCATION';
    var iconHtml = [
      '<div class="uber-marker-container">',
      '  <div class="uber-speech-bubble pickup-bubble">',
      '    <span class="bubble-pulse-dot"></span>',
      '    <span class="bubble-text">' + label + '</span>',
      '  </div>',
      '  <div class="uber-pickup-beacon">',
      '    <div class="beacon-ring"></div>',
      '    <div class="beacon-ring delay"></div>',
      '    <div class="beacon-core"></div>',
      '  </div>',
      '</div>'
    ].join('');

    var icon = L.divIcon({
      html: iconHtml,
      className: 'uber-custom-pin-wrap',
      iconSize: [160, 64],
      iconAnchor: [80, 56]
    });

    var marker = L.marker(latLng, { icon: icon, zIndexOffset: 800 });
    marker.setLabel = function (text) {
      var el = marker.getElement();
      if (el) {
        var t = el.querySelector('.bubble-text');
        if (t) t.textContent = text;
      }
    };
    return marker;
  };

  /**
   * Create an Uber-style Destination Dropoff Marker
   */
  UberMap.createDropoffMarker = function (latLng, label) {
    label = label || 'DESTINATION';
    var iconHtml = [
      '<div class="uber-marker-container">',
      '  <div class="uber-speech-bubble dropoff-bubble">',
      '    <span class="bubble-icon">🏁</span>',
      '    <span class="bubble-text">' + label + '</span>',
      '  </div>',
      '  <div class="uber-dropoff-pin">',
      '    <div class="dropoff-diamond"></div>',
      '    <div class="dropoff-shadow"></div>',
      '  </div>',
      '</div>'
    ].join('');

    var icon = L.divIcon({
      html: iconHtml,
      className: 'uber-custom-pin-wrap',
      iconSize: [160, 64],
      iconAnchor: [80, 56]
    });

    var marker = L.marker(latLng, { icon: icon, zIndexOffset: 800 });
    marker.setLabel = function (text) {
      var el = marker.getElement();
      if (el) {
        var t = el.querySelector('.bubble-text');
        if (t) t.textContent = text;
      }
    };
    return marker;
  };

  /**
   * Create an Uber/Ola Top-Down 3D-Styled Vector Vehicle Marker with Projector Headlights
   */
  UberMap.createVehicleMarker = function (latLng, options) {
    options = options || {};
    var carId = 'car-' + Math.random().toString(36).substring(2, 8);
    var bodyColor = options.color || '#8b5cf6';
    var secondaryColor = options.secondary || '#6d28d9';
    var hasHeadlights = options.headlights !== false;
    var size = options.size || 44;

    var html = [
      '<div class="uber-vehicle-anchor" id="' + carId + '">',
      '  <div class="uber-vehicle-rotator" style="transform: rotate(' + (options.bearing || 0) + 'deg);">',
      hasHeadlights ? '    <div class="uber-headlight-beam"></div>' : '',
      '    <svg class="uber-car-svg" width="' + (size * 0.72) + '" height="' + size + '" viewBox="0 0 36 50" fill="none">',
      '      <defs>',
      '        <linearGradient id="chassis-' + carId + '" x1="0" y1="0" x2="36" y2="50" gradientUnits="userSpaceOnUse">',
      '          <stop offset="0%" stop-color="' + bodyColor + '" />',
      '          <stop offset="100%" stop-color="' + secondaryColor + '" />',
      '        </linearGradient>',
      '        <linearGradient id="roof-' + carId + '" x1="0" y1="0" x2="0" y2="1">',
      '          <stop offset="0%" stop-color="#1e1b4b" />',
      '          <stop offset="100%" stop-color="#0f0c24" />',
      '        </linearGradient>',
      '        <filter id="shadow-' + carId + '" x="-20%" y="-20%" width="140%" height="140%">',
      '          <feDropShadow dx="0" dy="3" stdDeviation="3" flood-color="#000" flood-opacity="0.6"/>',
      '        </filter>',
      '      </defs>',
      '      <!-- Shadow -->',
      '      <ellipse cx="18" cy="26" rx="14" ry="22" fill="rgba(0,0,0,0.5)" filter="blur(2px)"/>',
      '      <!-- Wheels -->',
      '      <rect x="2" y="8" width="4" height="9" rx="2" fill="#0f172a" />',
      '      <rect x="30" y="8" width="4" height="9" rx="2" fill="#0f172a" />',
      '      <rect x="2" y="33" width="4" height="9" rx="2" fill="#0f172a" />',
      '      <rect x="30" y="33" width="4" height="9" rx="2" fill="#0f172a" />',
      '      <!-- Chassis Body -->',
      '      <rect x="5" y="3" width="26" height="44" rx="8" fill="url(#chassis-' + carId + ')" stroke="rgba(255,255,255,0.25)" stroke-width="1" filter="url(#shadow-' + carId + ')"/>',
      '      <!-- Front Windshield -->',
      '      <path d="M8 15 C8 13, 11 12, 14 12 L22 12 C25 12, 28 13, 28 15 L26 21 C26 22, 10 22, 10 21 Z" fill="#07050f" stroke="rgba(255,255,255,0.3)" stroke-width="0.8"/>',
      '      <!-- Roof -->',
      '      <rect x="9" y="21" width="18" height="13" rx="3" fill="url(#roof-' + carId + ')"/>',
      '      <!-- Rear Windshield -->',
      '      <path d="M10 36 C10 35, 12 34, 15 34 L21 34 C24 34, 26 35, 26 36 L27 39 C27 40, 9 40, 9 39 Z" fill="#07050f" stroke="rgba(255,255,255,0.2)" stroke-width="0.6"/>',
      '      <!-- Dual Xenon Projector Headlights -->',
      '      <circle cx="9" cy="4.5" r="2.2" fill="#fef08a" stroke="#fff" stroke-width="0.5"/>',
      '      <circle cx="27" cy="4.5" r="2.2" fill="#fef08a" stroke="#fff" stroke-width="0.5"/>',
      '      <!-- Red Tail Lights -->',
      '      <rect x="7" y="45.5" width="4.5" height="1.8" rx="0.8" fill="#ef4444" stroke="#f87171" stroke-width="0.3"/>',
      '      <rect x="24.5" y="45.5" width="4.5" height="1.8" rx="0.8" fill="#ef4444" stroke="#f87171" stroke-width="0.3"/>',
      '    </svg>',
      '  </div>',
      '</div>'
    ].join('');

    var icon = L.divIcon({
      html: html,
      className: 'uber-vehicle-icon-wrap',
      iconSize: [size, size],
      iconAnchor: [size / 2, size / 2]
    });

    var marker = L.marker(latLng, { icon: icon, zIndexOffset: 950 });
    marker._carId = carId;
    marker._bearing = options.bearing || 0;
    marker._currentLatLng = L.latLng(latLng);

    /**
     * Smooth 60fps Interpolated Movement (LERP) with Dynamic Bearing Heading
     */
    marker.moveTo = function (nextLatLng, durationMs) {
      durationMs = durationMs || 1600;
      var target = L.latLng(nextLatLng);
      var start = marker._currentLatLng;

      // Calculate bearing towards next target
      var newBearing = UberMap.calculateBearing(start.lat, start.lng, target.lat, target.lng);
      marker.setBearing(newBearing);

      var startTime = performance.now();

      function animate(now) {
        var elapsed = now - startTime;
        var progress = Math.min(elapsed / durationMs, 1);
        // Smooth cubic ease-out
        var ease = 1 - Math.pow(1 - progress, 3);

        var currentLat = start.lat + (target.lat - start.lat) * ease;
        var currentLng = start.lng + (target.lng - start.lng) * ease;

        marker.setLatLng([currentLat, currentLng]);
        marker._currentLatLng = L.latLng(currentLat, currentLng);

        if (progress < 1) {
          requestAnimationFrame(animate);
        }
      }

      requestAnimationFrame(animate);
    };

    /**
     * Smoothly rotate the car's heading to point in the direction of travel
     */
    marker.setBearing = function (deg) {
      marker._bearing = deg;
      var el = document.getElementById(marker._carId);
      if (el) {
        var rotator = el.querySelector('.uber-vehicle-rotator');
        if (rotator) {
          rotator.style.transform = 'rotate(' + Math.round(deg) + 'deg)';
        }
      }
    };

    return marker;
  };

  /**
   * Create an Uber/Ola Multi-Layered Glowing Route with Animated Traffic Flow Particles
   */
  UberMap.createRoute = function (map, pts) {
    if (!pts || pts.length < 2) return null;

    // Layer 1: Dark Outer Road Casing for High Contrast
    var casing = L.polyline(pts, {
      color: '#030108',
      weight: 10,
      opacity: 0.95,
      lineCap: 'round',
      lineJoin: 'round'
    }).addTo(map);

    // Layer 2: Neon Purple / Cyan Wide Ambient Glow Aura
    var glow = L.polyline(pts, {
      color: '#8b5cf6',
      weight: 8,
      opacity: 0.45,
      className: 'uber-route-glow',
      lineCap: 'round',
      lineJoin: 'round'
    }).addTo(map);

    // Layer 3: Solid Gradient Core Highway Line
    var core = L.polyline(pts, {
      color: '#c084fc',
      weight: 4.5,
      opacity: 1,
      className: 'uber-route-core',
      lineCap: 'round',
      lineJoin: 'round'
    }).addTo(map);

    // Layer 4: Streaming Animated Traffic Flow Dashes (Cyan pulse moving from pickup to destination)
    var flow = L.polyline(pts, {
      color: '#38bdf8',
      weight: 3.5,
      dashArray: '10, 18',
      opacity: 0.95,
      className: 'uber-route-flow',
      lineCap: 'round',
      lineJoin: 'round'
    }).addTo(map);

    return {
      setLatLngs: function (newPts) {
        casing.setLatLngs(newPts);
        glow.setLatLngs(newPts);
        core.setLatLngs(newPts);
        flow.setLatLngs(newPts);
      },
      getLatLngs: function () {
        return casing.getLatLngs();
      },
      getBounds: function () {
        return casing.getBounds();
      },
      remove: function () {
        map.removeLayer(casing);
        map.removeLayer(glow);
        map.removeLayer(core);
        map.removeLayer(flow);
      }
    };
  };

  /**
   * Spawn ambient wandering idle fleet cars nearby (creates the authentic Uber/Ola live platform atmosphere)
   */
  UberMap.createAmbientFleet = function (map, centerLatLng, count) {
    count = count || 4;
    var ambientCars = [];
    var center = L.latLng(centerLatLng);

    var carColors = [
      { color: '#8b5cf6', secondary: '#4c1d95' }, // SwiftGo Purple
      { color: '#06b6d4', secondary: '#083344' }, // Comfort Cyan
      { color: '#10b981', secondary: '#064e3b' }, // Electric Green
      { color: '#ec4899', secondary: '#831843' }  // Hopr Pink
    ];

    for (var i = 0; i < count; i++) {
      // Offset randomly within ~600m
      var dLat = (Math.random() - 0.5) * 0.012;
      var dLng = (Math.random() - 0.5) * 0.014;
      var carPos = [center.lat + dLat, center.lng + dLng];
      var conf = carColors[i % carColors.length];
      var initialBearing = Math.floor(Math.random() * 360);

      var car = UberMap.createVehicleMarker(carPos, {
        color: conf.color,
        secondary: conf.secondary,
        bearing: initialBearing,
        size: 38,
        headlights: true
      }).addTo(map);

      ambientCars.push(car);
    }

    // Wander gently along streets every 4-5 seconds
    var wanderInterval = setInterval(function () {
      ambientCars.forEach(function (car) {
        var cur = car.getLatLng();
        var moveLat = (Math.random() - 0.5) * 0.003;
        var moveLng = (Math.random() - 0.5) * 0.0035;
        var next = [cur.lat + moveLat, cur.lng + moveLng];
        car.moveTo(next, 3800);
      });
    }, 4500);

    return {
      remove: function () {
        clearInterval(wanderInterval);
        ambientCars.forEach(function (c) { map.removeLayer(c); });
      }
    };
  };

  /**
   * 3D Perspective Tilt Toggle Button Control for Leaflet
   */
  UberMap.add3DControl = function (map, mapWrapElement) {
    var is3D = false;
    var control = L.control({ position: 'topright' });

    control.onAdd = function () {
      var div = L.DomUtil.create('div', 'leaflet-bar uber-3d-toggle-bar');
      div.innerHTML = '<button type="button" class="uber-3d-btn" title="Toggle 3D Isometric / 2D Top-Down View" aria-label="3D View">📐 <b>3D</b></button>';
      div.onclick = function (e) {
        e.stopPropagation();
        e.preventDefault();
        is3D = !is3D;
        if (mapWrapElement) {
          mapWrapElement.classList.toggle('map-perspective-3d', is3D);
        }
        var btn = div.querySelector('.uber-3d-btn');
        if (btn) {
          btn.innerHTML = is3D ? '🗺️ <b>2D</b>' : '📐 <b>3D</b>';
          btn.classList.toggle('active', is3D);
        }
        if (window.showToast) {
          window.showToast(is3D ? '3D Isometric Camera Active' : '2D Top-Down View Active', 'info');
        }
        if (window.playChime) window.playChime('click');
        setTimeout(function () { map.invalidateSize(); }, 350);
      };
      return div;
    };

    control.addTo(map);
  };

  window.UberMap = UberMap;

})(window);
