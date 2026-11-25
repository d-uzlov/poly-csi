my_id=$1
file=$2

lock_version=poly_csi_lock_2

content=$(cat "$file") || exit 11
read -r header l_id l_start l_end _ << EOF
$content
EOF

case "$header" in
"") exit 30 ;;
"$lock_version")
	: ${l_id:?} ${l_start:?} ${l_end:?}
	if [ ! "$l_id" = "$my_id" ]; then exit 22; fi
	;;
*) exit 31 ;;
esac

: > "$file" || exit 19
