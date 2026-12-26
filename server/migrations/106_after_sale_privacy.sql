-- Security review: what the seller never shared in a data room stays theirs
-- after the sale. True for a file the new owner couldn't open as the buyer: an
-- older version, one in a folder only the seller could see, or one for buyers
-- under a letter of intent when this sale never had one. Set when ownership moves (repos.TransferProductOwnership).
ALTER TABLE data_room_files ADD COLUMN former_owner_only BOOLEAN NOT NULL DEFAULT false;

UPDATE data_room_files f SET former_owner_only = true
  FROM products p, data_room_folders fo
 WHERE p.id = f.product_id AND fo.id = f.folder_id
   AND p.former_owner_id IS NOT NULL AND p.ownership_transferred_at IS NOT NULL
   AND f.uploaded_by = p.former_owner_id AND f.created_at <= p.ownership_transferred_at
   AND (EXISTS (SELECT 1 FROM data_room_files n WHERE n.id = f.replaced_by AND n.created_at <= p.ownership_transferred_at)
        OR ((fo.access_level = 'seller_only' OR (fo.access_level = 'loi' AND NOT EXISTS (
                SELECT 1 FROM deals d JOIN listings l ON l.id = d.listing_id
                 WHERE l.product_id = p.id AND d.buyer_id = p.owner_id AND d.dd_ends_at IS NOT NULL)))
            AND NOT EXISTS (SELECT 1 FROM data_room_grants g WHERE g.folder_id = fo.id AND g.user_id = p.owner_id)))
   AND NOT EXISTS (SELECT 1 FROM dd_question_files qf JOIN dd_questions q ON q.id = qf.question_id
                    WHERE qf.file_id = f.id AND q.asked_by = p.owner_id);
