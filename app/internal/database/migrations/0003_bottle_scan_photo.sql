-- Photo scannée de l'exemplaire (source primaire — cf. README §7.2).
-- On stocke uniquement l'extension du fichier ; le fichier vit sur disque
-- ({PHOTO_DIR}/{bottle_id}.{ext}) et est servi via /photo/{id}. Vide = pas de photo.
ALTER TABLE cellar_bottle ADD COLUMN scan_photo_ext TEXT NOT NULL DEFAULT '';
